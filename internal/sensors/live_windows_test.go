package sensors

import (
	"flag"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Explicit diagnostic only. No network requests, installation, configuration
// writes, driver changes or device display commands.
var liveArchive = flag.String("pawnio-test-archive", "", "official signed module archive for a three second read-only diagnostic")

func TestPawnIOLive(t *testing.T) {
	if *liveArchive == "" {
		t.Skip("opt-in local sensor test")
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Fatal("requires elevated diagnostic")
	}
	raw, err := os.ReadFile(*liveArchive)
	if err != nil {
		t.Fatal(err)
	}
	cpu := currentModule()
	blob, err := extractModule(cpu, raw)
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadSensor(cpu, blob)
	if err != nil {
		t.Fatal("open sensor", err)
	}
	defer d.close()
	tempOK, powerOK := false, false
	for i := 0; i <= 3; i++ {
		if i != 0 {
			time.Sleep(time.Second)
		}
		degrees, power := d.sample()
		t.Logf("CPU %d C, %d W", degrees, power)
		tempOK = tempOK || degrees > 0
		powerOK = powerOK || power > 0
	}
	if !tempOK || !powerOK {
		t.Fatal("incomplete telemetry")
	}
}
