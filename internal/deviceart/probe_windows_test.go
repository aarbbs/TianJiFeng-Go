package deviceart

import (
	"os"
	"testing"

	"tianjifeng/internal/panel"
)

// Opt-in smoke test. Only the normal info handshake is sent. Never switch
// into live mode, transfer an asset or restart a connected display here.
func TestReadOnlyTarget(t *testing.T) {
	port := os.Getenv("TJF_READONLY_PORT")
	if port == "" {
		t.Skip("no opt-in port")
	}
	device, err := Target(port)
	if err != nil || device.Port != port || device.ID == "" {
		t.Fatal("no unique matching USB display")
	}
	p, err := panel.Connect(port)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	again, err := Target(port)
	if err != nil || again != device || !p.(interface{ Quiet() bool }).Quiet() {
		t.Fatal("unstable display or unexpected pending data")
	}
}
