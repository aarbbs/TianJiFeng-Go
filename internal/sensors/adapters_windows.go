package sensors

import (
	"golang.org/x/sys/windows"
	"strings"
	"tianjifeng/internal/prefs"
	"time"
	"unsafe"
)

// WDDM lists render-only integrated GPUs as well as adapters driving a display.
// Use the SDK's x64 d3dkmthk.h layouts. Keep NVML indices independent.
var gdi = windows.NewLazySystemDLL("gdi32.dll")
var enumAdapters = gdi.NewProc("D3DKMTEnumAdapters2")
var queryAdapter = gdi.NewProc("D3DKMTQueryAdapterInfo")
var closeAdapter = gdi.NewProc("D3DKMTCloseAdapter")
var queryStats = gdi.NewProc("D3DKMTQueryStatistics")

type adapterInfo struct {
	Handle             uint32
	LUID               windows.LUID
	Sources, Preferred uint32
}
type wddm struct {
	names   [prefs.MaxGPUs]string
	handles [prefs.MaxGPUs]adapterInfo
	next    time.Time
	active  windows.LUID
	running [64]uint64
	at      time.Time
}

func adapterQuery[T any](h, kind uint32, data *T) bool {
	q := struct {
		Handle, Kind uint32
		Data         *T
		Size         uint32
	}{h, kind, data, uint32(unsafe.Sizeof(*data))}
	r, _, _ := queryAdapter.Call(uintptr(unsafe.Pointer(&q)))
	return int32(r) >= 0
}
func closeWDDM(a adapterInfo) {
	if a.Handle != 0 {
		closeAdapter.Call(uintptr(unsafe.Pointer(&a.Handle)))
	}
}
func (w *wddm) close() {
	for _, h := range w.handles {
		closeWDDM(h)
	}
	*w = wddm{}
}
func (w *wddm) discover(now time.Time) {
	if now.Before(w.next) {
		return
	}
	// Keep the utilization baseline across refreshes of the same adapter.
	active, at, running := w.active, w.at, w.running
	w.close()
	w.active, w.at, w.running = active, at, running
	w.next = now.Add(time.Minute)
	if enumAdapters.Find() != nil || queryAdapter.Find() != nil || closeAdapter.Find() != nil {
		return
	}
	var all [32]adapterInfo
	request := struct {
		Count uint32
		Data  *adapterInfo
	}{uint32(len(all)), &all[0]}
	if rc, _, _ := enumAdapters.Call(uintptr(unsafe.Pointer(&request))); int32(rc) < 0 {
		return
	}
	slot, nvidia := 0, 0
	for _, a := range all[:min(len(all), int(request.Count))] {
		var fields [4][260]uint16
		var flags uint32
		if slot >= len(w.names) || !adapterQuery(a.Handle, 8, &fields) || adapterQuery(a.Handle, 15, &flags) && flags&4 != 0 {
			closeWDDM(a)
			continue
		}
		name := strings.TrimSpace(windows.UTF16ToString(fields[0][:]))
		if name == "" || strings.Contains(name, "Microsoft Basic") {
			closeWDDM(a)
			continue
		}
		// Preserve the NVML-first menu order even when NVML isn't loaded.
		pos := slot
		if isNVIDIA(name) {
			pos = nvidia
			nvidia++
			copy(w.names[pos+1:slot+1], w.names[pos:slot])
			copy(w.handles[pos+1:slot+1], w.handles[pos:slot])
		}
		w.names[pos], w.handles[pos] = name, a
		slot++
	}
}

func isNVIDIA(name string) bool { return strings.Contains(strings.ToUpper(name), "NVIDIA") }

func (w *wddm) needsNVML(index int) bool {
	// An unavailable WDDM enumerator must not break NVML-only machines.
	return w.names[0] == "" || isNVIDIA(w.names[index])
}
func (w *wddm) load(id windows.LUID, now time.Time) int {
	if queryStats.Find() != nil {
		return missing
	}
	// D3DKMT_QUERYSTATISTICS has a 0x308-byte result union at offset 24,
	// followed by a node selector at offset 0x320.
	type statistics struct {
		Kind    uint32
		ID      windows.LUID
		Process uintptr
		Result  [97]uint64
		Node    uint32
	}
	var q statistics
	q.ID = id
	if rc, _, _ := queryStats.Call(uintptr(unsafe.Pointer(&q))); int32(rc) < 0 {
		return missing
	}
	nodes := min(len(w.running), int(q.Result[0]>>32))
	elapsed := now.Sub(w.at).Nanoseconds() / 100
	valid := id == w.active && elapsed > 0 && elapsed < 100000000
	w.active, w.at = id, now
	peak := missing
	for i := 0; i < nodes; i++ {
		q = statistics{Kind: 5, ID: id, Node: uint32(i)}
		if rc, _, _ := queryStats.Call(uintptr(unsafe.Pointer(&q))); int32(rc) < 0 {
			continue
		}
		current := q.Result[0]
		if valid && current >= w.running[i] {
			pct := float64(current-w.running[i]) * 100 / float64(elapsed)
			peak = max(peak, int(min(100.0, pct+0.5)))
		}
		w.running[i] = current
	}
	return peak
}
func (w *wddm) extend(m *Sample, index int) {
	for i, name := range w.names {
		if name == "" {
			continue
		}
		slot := 0
		for slot < len(m.Adapters) && m.Adapters[slot] != "" && !strings.EqualFold(name, m.Adapters[slot]) {
			slot++
		}
		if slot == len(m.Adapters) {
			continue
		}
		m.Adapters[slot] = name
		if slot != index || m.Adapter != "" {
			continue
		}
		m.Adapter = name
		m.Source = "Windows · WDDM"
		adapter := w.handles[i]
		var perf struct {
			Index            uint32
			Counters         [5]uint64
			Fan, Power, Temp uint32
			State            byte
		}
		if adapterQuery(adapter.Handle, 62, &perf) && perf.Temp > 0 && perf.Temp <= 1500 {
			m.GPUTemp = int(perf.Temp+5) / 10
		}
		m.GPU = w.load(adapter.LUID, m.Time)
	}
}
