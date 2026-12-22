package sensors

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"tianjifeng/internal/prefs"
	"tianjifeng/internal/winpath"
)

// One long-lived stdio client, with a single request in flight. Only the
// read-only overview tool is used. No Codex installation or token is needed.
type argusClient struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Scanner
	next   int
	retry  time.Time
}

func (a *argusClient) open() error {
	path := winpath.ProgramFile(`Argus\argus.exe`)
	if _, err := os.Stat(path); err != nil {
		return err
	}
	cmd := exec.Command(path, "--mcp")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return err
	}
	a.cmd = cmd
	a.input = in
	a.output = bufio.NewScanner(out)
	a.output.Buffer(make([]byte, 8192), 1<<20)
	return nil
}

func (a *argusClient) close() {
	if a.cmd == nil {
		return
	}
	a.input.Close()
	a.cmd.Process.Kill()
	a.cmd.Wait()
	a.cmd = nil
}

func (a *argusClient) request(method string, params any) (json.RawMessage, error) {
	a.next++
	id := a.next
	msg := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if method != "notifications/initialized" {
		msg["id"] = id
	}
	if err := json.NewEncoder(a.input).Encode(msg); err != nil {
		return nil, err
	}
	if method == "notifications/initialized" {
		return nil, nil
	}
	for a.output.Scan() {
		var r struct {
			ID     int
			Result json.RawMessage
		}
		if json.Unmarshal(a.output.Bytes(), &r) != nil || r.ID != id {
			continue
		}
		if r.Result == nil {
			return nil, errors.New("Argus request failed")
		}
		return r.Result, nil
	}
	return nil, io.ErrUnexpectedEOF
}

func (a *argusClient) read(ctx context.Context, index int) (Sample, error) {
	now := time.Now()
	if now.Before(a.retry) {
		return Sample{}, errors.New("Argus reconnect pending")
	}
	fresh := a.cmd == nil
	fail := func(err error) (Sample, error) {
		a.close()
		a.retry = time.Now().Add(20 * time.Second)
		return Sample{}, err
	}
	if fresh {
		if err := a.open(); err != nil {
			return fail(err)
		}
	}
	proc := a.cmd.Process
	timeout, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	stop := context.AfterFunc(timeout, func() { proc.Kill() })
	defer cancel()
	defer stop()
	if fresh {
		_, err := a.request("initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": struct{}{}, "clientInfo": map[string]string{"name": "TianJiFeng-Go", "version": prefs.Version}})
		if err != nil {
			return fail(err)
		}
		if _, err = a.request("notifications/initialized", struct{}{}); err != nil {
			return fail(err)
		}
	}
	raw, err := a.request("tools/call", map[string]any{"name": "get_overview", "arguments": struct{}{}})
	if err != nil {
		return fail(err)
	}
	var reply struct {
		IsError bool
		Content []struct{ Text string }
	}
	if json.Unmarshal(raw, &reply) != nil || reply.IsError || len(reply.Content) == 0 {
		return fail(errors.New("Argus unavailable"))
	}
	result, err := parseOverview([]byte(reply.Content[0].Text), time.Now(), index)
	if err != nil {
		return fail(err)
	}
	return result, nil
}

func parseOverview(raw []byte, now time.Time, index int) (Sample, error) {
	var o struct {
		SampledAt time.Time
		CPU       struct {
			Name                                                 string
			BusiestLogicalProcessorPercent                       *float64
			UsagePercent, PackageCelsius, ClockMHz, PackageWatts *float64
		}
		Memory struct{ UsedPercent, HottestModuleCelsius, CachedMiB *float64 }
		GPUs   []struct {
			Celsius, UsagePercent         *float64
			HotspotCelsius, MemoryCelsius *float64
			Name                          string
			DedicatedTotalMiB             float64
			DedicatedUsedMiB, Watts       *float64
		}
	}
	m := EmptySample(now)
	if json.Unmarshal(raw, &o) != nil || now.Sub(o.SampledAt) > 5*time.Second || o.SampledAt.Sub(now) > 2*time.Second {
		return m, errors.New("Argus sample stale")
	}
	m.CPU = rounded(o.CPU.UsagePercent, 100)
	m.BusiestThread = rounded(o.CPU.BusiestLogicalProcessorPercent, 100)
	m.RAMCached = rounded(o.Memory.CachedMiB, 1<<30)
	m.CPUTemp = rounded(o.CPU.PackageCelsius, 150)
	m.Memory = rounded(o.Memory.UsedPercent, 100)
	m.Processor = o.CPU.Name
	m.CPUMHz = rounded(o.CPU.ClockMHz, 20000)
	m.CPUWatts = rounded(o.CPU.PackageWatts, 5000)
	m.RAMTemp = rounded(o.Memory.HottestModuleCelsius, 150)
	for i, g := range o.GPUs {
		if i >= len(m.Adapters) {
			break
		}
		m.Adapters[i] = g.Name
	}
	if index == 0 {
		// Prefer the adapter with a temperature and the most dedicated memory.
		best := -1.0
		for i, g := range o.GPUs {
			score := g.DedicatedTotalMiB
			if rounded(g.Celsius, 150) != missing {
				score += 1e8
			}
			if score > best {
				index = i + 1
				best = score
			}
		}
	}
	if index > 0 && index <= len(o.GPUs) {
		g := o.GPUs[index-1]
		m.GPUTemp = rounded(g.Celsius, 150)
		m.GPUHotspot = rounded(g.HotspotCelsius, 150)
		m.VRAMTemp = rounded(g.MemoryCelsius, 150)
		m.GPU = rounded(g.UsagePercent, 100)
		m.Adapter = g.Name
		m.GPUWatts = rounded(g.Watts, 5000)
		if g.DedicatedTotalMiB > 0 {
			m.VRAMTotal = int(g.DedicatedTotalMiB + .5)
			m.VRAMUsed = rounded(g.DedicatedUsedMiB, 1<<30)
		}
	}
	m.Source = "Argus"
	return m, nil
}
