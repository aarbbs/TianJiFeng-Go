package winpath

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"unsafe"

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
	token, err := restrictedToolToken()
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
	checkToolDefaults(t, token)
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

func checkToolDefaults(t *testing.T, token windows.Token) {
	t.Helper()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	// Each result starts with a pointer to data inside the same buffer.
	var n uint32
	var owner struct {
		sid  *windows.SID
		data [128]byte
	}
	if err := windows.GetTokenInformation(token, windows.TokenOwner, (*byte)(unsafe.Pointer(&owner)), uint32(unsafe.Sizeof(owner)), &n); err != nil {
		t.Fatal("owner", err)
	}
	if owner.sid == nil || !owner.sid.Equals(user.User.Sid) {
		t.Fatal("restricted tool does not own its new objects")
	}
	var defaults struct {
		acl  *windows.ACL
		data [256]byte
	}
	if err := windows.GetTokenInformation(token, windows.TokenDefaultDacl, (*byte)(unsafe.Pointer(&defaults)), uint32(unsafe.Sizeof(defaults)), &n); err != nil {
		t.Fatal("default ACL", err)
	}
	acl := defaults.acl
	if acl == nil || acl.AceCount != 2 {
		t.Fatal("expected access only for the user and SYSTEM")
	}
	var hasUser, hasSystem bool
	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Mask != windows.GENERIC_ALL {
			t.Fatal("unexpected default access")
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		hasUser = hasUser || sid.Equals(user.User.Sid)
		hasSystem = hasSystem || sid.IsWellKnown(windows.WinLocalSystemSid)
	}
	if !hasUser || !hasSystem {
		t.Fatal("restricted tool is missing default access for the user or SYSTEM")
	}
}
