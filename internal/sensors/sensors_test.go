package sensors

import (
	"os"
	"testing"
	"time"

	"tianjifeng/internal/prefs"
)

func TestArgusOptions(t *testing.T) {
	now := time.Now()
	data := []byte(`{"sampledAt":"` + now.Format(time.RFC3339) + `","cpu":{"packageCelsius":53.5,"usagePercent":0,"name":"CPU A","clockMHz":4100,"packageWatts":51.1},"memory":{"hottestModuleCelsius":38},"gpus":[{"name":"A","celsius":25,"dedicatedTotalMiB":512},{"name":"B","celsius":44,"dedicatedTotalMiB":4096,"watts":35.4,"dedicatedUsedMiB":1024}]}`)
	m, err := parseOverview(data, now, 0)
	if err != nil || m.Adapter != "B" || m.CPUTemp != 54 || m.Adapters[0] != "A" || m.Adapters[1] != "B" || m.CPUWatts != 51 || m.GPUWatts != 35 || m.CPUMHz != 4100 || m.VRAMUsed != 1024 || m.RAMTemp != 38 || m.CPU != 0 || m.Memory != missing {
		t.Fatal(err, m)
	}
	m, err = parseOverview(data, now, 1)
	if err != nil || m.GPUTemp != 25 {
		t.Fatal(err, m)
	}
	if _, err = parseOverview(data, now.Add(10*time.Second), 0); err == nil {
		t.Fatal("stale data accepted")
	}
}

func TestArgusLive(t *testing.T) {
	if os.Getenv("TJF_TEST_ARGUS") == "" {
		t.Skip("requires local Argus")
	}
	var s sensors
	defer s.close()
	for _, gpu := range []int{0, 1, 2} {
		m := s.poll(t.Context(), prefs.Sensors{GPUIndex: gpu, Source: prefs.Argus})
		if m.CPUTemp == missing || m.Source != "Argus" {
			t.Fatal("CPU temperature unavailable", m.Source)
		}
		t.Logf("%s CPU %d GPU %d, %s", m.Source, m.CPUTemp, m.GPUTemp, m.Adapter)
	}
}

func TestAdapterSelection(t *testing.T) {
	var s sensors
	defer s.close()
	m := s.poll(t.Context(), prefs.Sensors{})
	if s.argus.cmd != nil {
		t.Fatal("automatic mode launched Argus")
	}
	t.Logf("WDDM %v", s.adapters.names)
	for i, name := range m.Adapters {
		if name != "" {
			cfg := prefs.Sensors{GPUIndex: i + 1}
			s.native(time.Now(), cfg)
			time.Sleep(120 * time.Millisecond)
			v := s.native(time.Now(), cfg)
			t.Logf("GPU %d %s, %s, %d C %d%%", i, v.Adapter, v.Source, v.GPUTemp, v.GPU)
			if v.Adapter != name {
				t.Fatal("GPU mismatch", name, v.Adapter)
			}
			if !isNVIDIA(name) && s.gpu.dll != nil {
				t.Fatal("NVML retained for", name)
			}
		}
	}
}

func TestNVMLDemand(t *testing.T) {
	var w wddm
	if !w.needsNVML(0) {
		t.Fatal("no fallback when WDDM is unavailable")
	}
	w.names[0], w.names[1] = "NVIDIA GeForce", "AMD Radeon"
	if !w.needsNVML(0) || w.needsNVML(1) {
		t.Fatal("unexpected adapter selection")
	}
	var s sensors
	defer s.close()
	s.basicGPU = true
	basic := s.native(time.Now(), prefs.Sensors{})
	if basic.Source == "Windows · WDDM" && basic.GPUTemp >= 0 && s.gpu.dll != nil {
		t.Fatal("first utilization sample loaded NVML unnecessarily")
	}
	s.basicGPU = false
	first := s.native(time.Now(), prefs.Sensors{})
	loaded := s.gpu.dll != nil
	for range 3 {
		fallback := s.native(time.Now(), prefs.Sensors{DisableNVML: true})
		if s.gpu.dll != nil || s.gpu.device != 0 || s.gpu.shutdown != nil || !s.gpu.retry.IsZero() {
			t.Fatal("NVML was not released")
		}
		if fallback.Memory < 0 || fallback.Source == "Windows + NVML" {
			t.Fatal(fallback)
		}
		again := s.native(time.Now(), prefs.Sensors{})
		if loaded && (s.gpu.dll == nil || again.Adapter != first.Adapter) {
			t.Fatal("NVML did not resume")
		}
	}
	s.close()
	if s.gpu.dll != nil || s.adapters.names[0] != "" {
		t.Fatal("pause left a GPU open")
	}
}

func TestNativeFallback(t *testing.T) {
	var s sensors
	defer s.close()
	m := s.native(time.Now(), prefs.Sensors{})
	t.Logf("%s, GPU %d C, memory %d%%", m.Source, m.GPUTemp, m.Memory)
	if m.Memory < 0 || m.CPUTemp != missing {
		t.Fatal("invalid native stats")
	}
}
