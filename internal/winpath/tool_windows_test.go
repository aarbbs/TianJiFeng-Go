package winpath

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestToolPrivileges(t *testing.T) {
	if os.Getenv("TJF_TOOL_TEST_CHILD") == "1" {
		current := windows.GetCurrentProcessToken()
		if current.IsElevated() {
			t.Fatal("external tool inherited admin privileges")
		}
		groups, err := current.GetTokenGroups()
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range groups.AllGroups() {
			if g.Sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) && g.Attributes&windows.SE_GROUP_ENABLED != 0 {
				t.Fatal("administrator group still enabled")
			}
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

func TestRestrictedDecoder(t *testing.T) {
	token, err := restrictedDecoderToken()
	if errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION) {
		t.Skip("no interactive token")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	if elevated, err := tokenElevated(token); err != nil || elevated {
		t.Fatal(elevated, err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestToolPrivileges$")
	cmd.Env = append(os.Environ(), "TJF_TOOL_TEST_CHILD=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(token), HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}
