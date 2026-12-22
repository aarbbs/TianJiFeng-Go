package sensors

import (
	"encoding/binary"
	"golang.org/x/sys/windows"
	"os"
	"testing"
	"time"
)

func TestCPUReadings(t *testing.T) {
	amd := moduleFor("AuthenticAMD", "AMD64 Family 26 Model 68 Stepping 0")
	intel := moduleFor("GenuineIntel", "Intel64 Family 6 Model 183 Stepping 1")
	if amd.intel || amd.name == "" || amd.model != 68 || !intel.intel || moduleFor("unknown", "").name != "" {
		t.Fatal(amd, intel)
	}
	if zenDegrees(42*8<<21) != 42 || zenDegrees(93*8<<21|1<<19) != 44 || zenDegrees(0) != missing || zenDegrees(^uint32(0)) != missing {
		t.Fatal("AMD")
	}
	if intelDegrees(100<<16, 1<<31|39<<16) != 61 || intelDegrees(100<<16, 39<<16) != missing || intelDegrees(0, 1<<31) != missing {
		t.Fatal("Intel")
	}
	now := time.Now()
	var meter energyMeter
	if meter.watts(now, 16<<8, 0xffff0000, amd) != missing || meter.watts(now.Add(time.Second), 16<<8, 39<<16, amd) != 40 || meter.watts(now.Add(time.Minute), 16<<8, 47<<16, amd) != missing {
		t.Fatal("counter rollover or stale")
	}
	if _, err := extractModule(amd, []byte("altered")); err == nil {
		t.Fatal("invalid module")
	}
	if path := os.Getenv("TJF_MODULE_ZIP"); path != "" {
		data, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		for _, m := range []cpuModule{intel, amd} {
			if _, e = extractModule(m, data); e != nil {
				t.Fatal(e)
			}
		}
		t.Log(currentModule().name, InspectKernel())
	}
}

func TestKernelPipe(t *testing.T) {
	id := "aaaaaaaaaaaaaa120000000000000000"
	h, err := windows.CreateNamedPipe(pipeName(id), windows.PIPE_ACCESS_INBOUND|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_MESSAGE|windows.PIPE_READMODE_MESSAGE|windows.PIPE_NOWAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 0, 256, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	k := KernelSession{pipe: h, started: time.Now()}
	defer k.Stop()
	pipe, err := windows.CreateFile(pipeName(id), windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(pipe)
	var data [16]byte
	binary.LittleEndian.PutUint32(data[:], 47)
	binary.LittleEndian.PutUint32(data[4:], 62)
	binary.LittleEndian.PutUint64(data[8:], uint64(time.Now().UnixMilli()))
	var n uint32
	if err = windows.WriteFile(pipe, data[:], &n, nil); err != nil {
		t.Fatal(err)
	}
	s := EmptySample(time.Now())
	k.apply(&s)
	if s.CPUTemp != 47 || s.CPUWatts != 62 || s.TemperatureSource != "PawnIO" {
		t.Fatal(s)
	}
	k.Stop()
	s = EmptySample(time.Now())
	k.apply(&s)
	if s.CPUTemp != missing || s.KernelInfo == "" {
		t.Fatal("session retained")
	}
}
