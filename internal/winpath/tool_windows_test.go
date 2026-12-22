package winpath

import (
	"errors"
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
	// An elevated service account (including the hosted Windows runner)
	// can lack a linked desktop token. In that case the tool must not run.
	if current := windows.GetCurrentProcessToken(); current.IsElevated() {
		user, err := current.GetLinkedToken()
		if errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION) {
			if err := StartTool(cmd); !errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION) || cmd.Process != nil {
				t.Fatalf("expected refusal without a linked token, got process %v, error %v", cmd.Process, err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		user.Close()
	}
	if err := StartTool(cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
