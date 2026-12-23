package winpath

import (
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Never pass the GUI's administrator token to an external tool.
func StartTool(cmd *exec.Cmd) error { return startTool(cmd, false) }

func StartDecoder(cmd *exec.Cmd) error { return startTool(cmd, true) }

func startTool(cmd *exec.Cmd, decoder bool) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if decoder {
		cmd.SysProcAttr.CreationFlags = windows.CREATE_NO_WINDOW
	}
	current := windows.GetCurrentProcessToken()
	elevated, err := tokenElevated(current)
	if err != nil {
		return err
	}
	if elevated {
		user, err := current.GetLinkedToken()
		if err == nil {
			// A linked identification token cannot be used with CreateProcessAsUser.
			var kind, n uint32
			err = windows.GetTokenInformation(user, windows.TokenType, (*byte)(unsafe.Pointer(&kind)), 4, &n)
			if err != nil || kind != windows.TokenPrimary {
				user.Close()
				if err == nil {
					err = windows.ERROR_BAD_TOKEN_TYPE
				}
			}
		}
		if err == windows.ERROR_BAD_TOKEN_TYPE || err == windows.ERROR_BAD_IMPERSONATION_LEVEL || (decoder && err == windows.ERROR_NO_SUCH_LOGON_SESSION) {
			user, err = restrictedToolToken()
		}
		if err != nil {
			return err
		}
		return startWithToken(cmd, user)
	}
	return cmd.Start()
}

// StartRestrictedDecoder retries a rejected linked token with a fresh primary token.
func StartRestrictedDecoder(cmd *exec.Cmd) error {
	user, err := restrictedToolToken()
	if err != nil {
		return err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return startWithToken(cmd, user)
}

func startWithToken(cmd *exec.Cmd, user windows.Token) error {
	defer user.Close()
	elevated, err := tokenElevated(user)
	if err != nil {
		return err
	}
	if elevated {
		return windows.ERROR_ACCESS_DENIED
	}
	cmd.SysProcAttr.Token = syscall.Token(user)
	return cmd.Start()
}

func tokenElevated(t windows.Token) (bool, error) {
	var value, n uint32
	err := windows.GetTokenInformation(t, windows.TokenElevation, (*byte)(unsafe.Pointer(&value)), 4, &n)
	return value != 0, err
}

var createRestrictedToken = windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")

// An interactive administrator may have no usable linked primary token.
// Drop privileges and administrator membership before launching a tool.
func restrictedToolToken() (windows.Token, error) {
	var current, child windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_ADJUST_DEFAULT|windows.TOKEN_ASSIGN_PRIMARY|windows.TOKEN_QUERY, &current); err != nil {
		return 0, err
	}
	defer current.Close()
	groups, err := current.GetTokenGroups()
	if err != nil {
		return 0, err
	}
	interactive := false
	for _, g := range groups.AllGroups() {
		if g.Sid.IsWellKnown(windows.WinInteractiveSid) && g.Attributes&windows.SE_GROUP_ENABLED != 0 {
			interactive = true
		}
	}
	if !interactive {
		return 0, windows.ERROR_NO_SUCH_LOGON_SESSION
	}
	admin, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return 0, err
	}
	medium, err := windows.CreateWellKnownSid(windows.WinMediumLabelSid)
	if err != nil {
		return 0, err
	}
	disable := windows.SIDAndAttributes{Sid: admin}
	const disableMaxPrivilege, luaToken = 1, 4
	ok, _, err := createRestrictedToken.Call(uintptr(current), disableMaxPrivilege|luaToken, 1, uintptr(unsafe.Pointer(&disable)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&child)))
	if ok == 0 {
		return 0, err
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: medium, Attributes: windows.SE_GROUP_INTEGRITY}}
	if err := windows.SetTokenInformation(child, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), label.Size()); err != nil {
		child.Close()
		return 0, err
	}
	if err := setToolDefaults(child); err != nil {
		child.Close()
		return 0, err
	}
	return child, nil
}

// A token derived from an elevated process can still default to ownership
// and access by Administrators. Once that group is disabled, DLL startup
// can fail with STATUS_DLL_INIT_FAILED. Change only the child token's
// defaults for new objects, leaving the desktop and existing ACLs alone.
func setToolDefaults(child windows.Token) error {
	user, err := child.GetTokenUser()
	if err != nil {
		return err
	}
	owner := user.User.Sid
	sd, err := windows.SecurityDescriptorFromString("D:(A;;GA;;;SY)(A;;GA;;;" + owner.String() + ")")
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	// TOKEN_OWNER and TOKEN_DEFAULT_DACL each contain a single pointer.
	if err := windows.SetTokenInformation(child, windows.TokenOwner, (*byte)(unsafe.Pointer(&owner)), uint32(unsafe.Sizeof(owner))); err != nil {
		return err
	}
	return windows.SetTokenInformation(child, windows.TokenDefaultDacl, (*byte)(unsafe.Pointer(&acl)), uint32(unsafe.Sizeof(acl)))
}
