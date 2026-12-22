package app

import (
	"encoding/hex"
	"os"
	"testing"

	"tianjifeng/internal/panel"
)

// An optional recorded response can include a serial number. Keep it in
// memory and never print it or commit it as a test fixture.
func TestRecordedPanel(t *testing.T) {
	data := os.Getenv("TJF_RECORDED_INFO")
	if data == "" {
		t.Skip("set TJF_RECORDED_INFO to one hex-encoded info reply")
	}
	raw, err := hex.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = panel.VerifyPanel(raw); err != nil {
		t.Fatal(err)
	}
}
