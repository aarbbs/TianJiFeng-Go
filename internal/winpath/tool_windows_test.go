package winpath

import (
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

func TestToolPrivileges(t *testing.T) {
	if os.Getenv("TJF_TOOL_TEST_CHILD") == "1" {
		if windows.GetCurrentProcessToken().IsElevated() {
			t.Fatal("external tool inherited admin privileges")
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestToolPrivileges$")
	cmd.Env = append(os.Environ(), "TJF_TOOL_TEST_CHILD=1")
	if err := StartTool(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
