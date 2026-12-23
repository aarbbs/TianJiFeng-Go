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
	current := windows.GetCurrentProcessToken()
	elevated, err := tokenElevated(current)
	if err != nil {
		return err
	}
	if elevated {
		user, err := current.GetLinkedToken()
		if decoder && err == nil {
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
		if decoder && (err == windows.ERROR_NO_SUCH_LOGON_SESSION || err == windows.ERROR_BAD_IMPERSONATION_LEVEL || err == windows.ERROR_BAD_TOKEN_TYPE) {
			user, err = restrictedDecoderToken()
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
	user, err := restrictedDecoderToken()
	if err != nil {
		return err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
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

// With UAC disabled an interactive administrator may have no linked token.
// Drop privileges and administrator membership before launching the decoder.
func restrictedDecoderToken() (windows.Token, error) {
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
	return child, nil
}
