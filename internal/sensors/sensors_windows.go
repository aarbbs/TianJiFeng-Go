package sensors

import (
	"context"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"tianjifeng/internal/prefs"
)

const missing = -1

type Sample struct {
	CPU, GPU, Memory, CPUTemp, GPUTemp             int
	Time                                           time.Time
	Source, Adapter, Processor, TemperatureSource  string
	Adapters                                       [prefs.MaxGPUs]string
	CPUMHz, CPUWatts, GPUWatts, RAMTemp            int
	RAMUsed, RAMTotal, VRAMUsed, VRAMTotal         int
	UptimeMinutes                                  int
	KernelInfo                                     string
	KernelActive                                   bool
	GPUMHz, GPUFan                                 int
	GPUHotspot, VRAMTemp, BusiestThread, RAMCached int
}

func EmptySample(t time.Time) Sample {
	return Sample{CPU: missing, GPU: missing, Memory: missing, CPUTemp: missing, GPUTemp: missing, Time: t, Source: "Windows", CPUMHz: missing, CPUWatts: missing, GPUWatts: missing, RAMTemp: missing, VRAMUsed: missing, VRAMTotal: missing, GPUMHz: missing, GPUFan: missing, GPUHotspot: missing, VRAMTemp: missing, BusiestThread: missing, RAMCached: missing}
}

func rounded(v *float64, maxValue float64) int {
	if v == nil || *v < 0 || *v > maxValue {
		return missing
	}
	return int(*v + 0.5)
}

var kernel = windows.NewLazySystemDLL("kernel32.dll")
var systemTimes = kernel.NewProc("GetSystemTimes")
var memoryStatus = kernel.NewProc("GlobalMemoryStatusEx")

var tickCount = kernel.NewProc("GetTickCount64")
var powerInfo = windows.NewLazySystemDLL("powrprof.dll").NewProc("CallNtPowerInformation")

type processorPower struct{ Number, MaxMHz, CurrentMHz, Limit, MaxIdle, CurrentIdle uint32 }

type windowsStats struct {
	idle, total uint64
	processor   string
	power       []processorPower
}

func (w *windowsStats) update(s *Sample) {
	if s.CPUMHz < 0 && powerInfo.Find() == nil {
		if w.power == nil {
			w.power = make([]processorPower, windows.GetActiveProcessorCount(0xffff))
		}
		if len(w.power) > 0 {
			if rc, _, _ := powerInfo.Call(11, 0, 0, uintptr(unsafe.Pointer(&w.power[0])), uintptr(len(w.power))*unsafe.Sizeof(w.power[0])); rc == 0 {
				var total, n int
				for _, p := range w.power {
					if p.CurrentMHz > 0 && p.CurrentMHz <= 20000 {
						total += int(p.CurrentMHz)
						n++
					}
				}
				if n > 0 {
					s.CPUMHz = total / n
				}
			}
		}
	}
	var idle, kernelTime, user uint64
	ok, _, _ := systemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernelTime)), uintptr(unsafe.Pointer(&user)))
	if ok != 0 {
		total := kernelTime + user
		if s.CPU == missing && w.total > 0 && total > w.total && idle >= w.idle {
			delta := total - w.total
			s.CPU = 100 - int(min(delta, idle-w.idle)*100/delta)
		}
		w.idle, w.total = idle, total
	}
	if s.Processor == "" {
		if w.processor == "" {
			key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
			if err == nil {
				name, _, _ := key.GetStringValue("ProcessorNameString")
				w.processor = strings.TrimSpace(name)
				key.Close()
			}
		}
		s.Processor = w.processor
	}
	ticks, _, _ := tickCount.Call()
	s.UptimeMinutes = int(ticks / 60000)
	{
		var info struct {
			Length, Load uint32
			Sizes        [7]uint64
		}
		info.Length = uint32(unsafe.Sizeof(info))
		ok, _, _ = memoryStatus.Call(uintptr(unsafe.Pointer(&info)))
		if ok != 0 {
			if s.Memory == missing {
				s.Memory = int(info.Load)
			}
			s.RAMTotal = int(info.Sizes[0] >> 20)
			s.RAMUsed = int((info.Sizes[0] - info.Sizes[1]) >> 20)
		}
	}
}

// NVML is loaded from System32 only.
type nvml struct {
	dll                  *windows.DLL
	device               uintptr
	temp, load, shutdown *windows.Proc
	retry                time.Time
	index                int
	names                [prefs.MaxGPUs]string
	power, mem           *windows.Proc
	clock, fan           *windows.Proc
}

func (n *nvml) init() {
	// Own one module reference and release it even on a failed probe.
	defer func() {
		if n.device == 0 {
			n.close()
			n.retry = time.Now().Add(time.Minute)
		}
	}()
	h, err := windows.LoadLibraryEx("nvml.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return
	}
	n.dll = &windows.DLL{Name: "nvml.dll", Handle: h}
	init, _ := n.dll.FindProc("nvmlInit_v2")
	get, _ := n.dll.FindProc("nvmlDeviceGetHandleByIndex_v2")
	temp, _ := n.dll.FindProc("nvmlDeviceGetTemperature")
	load, _ := n.dll.FindProc("nvmlDeviceGetUtilizationRates")
	shutdown, _ := n.dll.FindProc("nvmlShutdown")
	if init == nil || get == nil || temp == nil || load == nil || shutdown == nil {
		return
	}
	if r, _, _ := init.Call(); r != 0 {
		return
	}
	n.shutdown = shutdown
	name, _ := n.dll.FindProc("nvmlDeviceGetName")
	for i := range n.names {
		var h uintptr
		if r, _, _ := get.Call(uintptr(i), uintptr(unsafe.Pointer(&h))); r != 0 {
			break
		}
		if name != nil {
			var b [128]byte
			if r, _, _ := name.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); r == 0 {
				n.names[i] = windows.ByteSliceToString(b[:])
			}
		}
		if i == n.index {
			n.device, n.temp, n.load = h, temp, load
		}
	}
	n.power, _ = n.dll.FindProc("nvmlDeviceGetPowerUsage")
	n.mem, _ = n.dll.FindProc("nvmlDeviceGetMemoryInfo")
	n.clock, _ = n.dll.FindProc("nvmlDeviceGetClockInfo")
	n.fan, _ = n.dll.FindProc("nvmlDeviceGetFanSpeed")
}

func (n *nvml) update(s *Sample) {
	if n.device == 0 && time.Now().After(n.retry) {
		n.close()
		n.init()
	}
	s.Adapters = n.names
	if n.device == 0 {
		return
	}
	s.Adapter = n.names[n.index]
	var value uint32
	if n.clock != nil {
		if r, _, _ := n.clock.Call(n.device, 0, uintptr(unsafe.Pointer(&value))); r == 0 && value < 20000 {
			s.GPUMHz = int(value)
		}
	}
	if n.fan != nil {
		if r, _, _ := n.fan.Call(n.device, uintptr(unsafe.Pointer(&value))); r == 0 && value <= 100 {
			s.GPUFan = int(value)
		}
	}
	if n.power != nil {
		if r, _, _ := n.power.Call(n.device, uintptr(unsafe.Pointer(&value))); r == 0 {
			s.GPUWatts = int((value + 500) / 1000)
		}
	}
	var mem struct{ Total, Free, Used uint64 }
	if n.mem != nil {
		if r, _, _ := n.mem.Call(n.device, uintptr(unsafe.Pointer(&mem))); r == 0 {
			s.VRAMTotal = int(mem.Total >> 20)
			s.VRAMUsed = int(mem.Used >> 20)
		}
	}
	if r, _, _ := n.temp.Call(n.device, 0, uintptr(unsafe.Pointer(&value))); r == 0 && value <= 150 {
		s.GPUTemp = int(value)
	}
	var load [2]uint32
	if r, _, _ := n.load.Call(n.device, uintptr(unsafe.Pointer(&load))); r == 0 && load[0] <= 100 {
		s.GPU = int(load[0])
	}
	if s.GPU != missing || s.GPUTemp != missing {
		s.Source = "Windows + NVML"
	}
}

func (n *nvml) close() {
	if n.shutdown != nil {
		n.shutdown.Call()
	}
	if n.dll != nil {
		n.dll.Release()
	}
	*n = nvml{index: n.index}
}

type sensors struct {
	windows  windowsStats
	gpu      nvml
	adapters wddm
	argus    argusClient
	basicGPU bool
}

func (s *sensors) updateGPU(m *Sample, index int, disableNVML bool) {
	s.adapters.discover(m.Time)
	allowed := !disableNVML && s.adapters.needsNVML(index)
	if !allowed || s.basicGPU {
		// WDDM computes utilization from two samples. A missing first delta
		// alone shouldn't load a driver DLL that can stay mapped until exit.
		warm := !s.adapters.at.IsZero() && m.Time.Sub(s.adapters.at) < 10*time.Second &&
			s.adapters.active == s.adapters.handles[index].LUID
		s.adapters.extend(m, index)
		if !allowed || (m.GPUTemp >= 0 && (m.GPU >= 0 || !warm)) {
			s.gpu.close()
			return
		}
	}
	if index != s.gpu.index {
		s.gpu.close()
		s.gpu.index = index
	}
	s.gpu.update(m)
	s.adapters.extend(m, index)
}

func (s *sensors) native(now time.Time, c prefs.Sensors) Sample {
	m := EmptySample(now)
	s.updateGPU(&m, max(0, c.GPUIndex-1), c.DisableNVML)
	s.windows.update(&m)
	return m
}

func (s *sensors) closeGPU() {
	s.gpu.close()
	s.adapters.close()
}

func (s *sensors) poll(ctx context.Context, c prefs.Sensors) Sample {
	var m Sample
	if c.Source == prefs.Argus {
		if a, err := s.argus.read(ctx, c.GPUIndex); err == nil {
			m = a
			s.windows.update(&m)
			if m.CPUTemp >= 0 {
				m.TemperatureSource = "Argus"
			}
			if m.Adapter == "" && c.GPUIndex == 0 {
				s.updateGPU(&m, 0, c.DisableNVML)
				if m.Source == "Windows + NVML" {
					m.Source = "Argus + NVML"
				} else if m.Source == "Windows · WDDM" {
					m.Source = "Argus + WDDM"
				}
			} else {
				s.closeGPU()
			}
		}
	} else {
		s.argus.close()
	}
	if m.Time.IsZero() {
		m = s.native(time.Now(), c)
	}
	return m
}

func (s *sensors) close() { s.argus.close(); s.closeGPU() }

type Request struct {
	prefs.Sensors
	Pause, BasicGPU bool
}

// Sensors are sampled independently. Slow or unavailable sources cannot
// block serial writes, video frames, or UI actions.
func Poll(ctx context.Context, requests <-chan Request, out chan Sample, reader *KernelSession) {
	var source sensors
	defer source.close()
	var req Request
	var tick <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case req = <-requests:
		case <-tick:
		}
		if req.Pause {
			source.close()
			tick = nil
			continue
		}
		source.basicGPU = req.BasicGPU
		m := source.poll(ctx, req.Sensors)
		if req.Source == prefs.PawnIO {
			reader.apply(&m)
		}
		select {
		case <-out:
		default:
		}
		out <- m
		tick = time.After(time.Duration([]int{1, 2, 5}[req.Interval]) * time.Second)
	}
}
