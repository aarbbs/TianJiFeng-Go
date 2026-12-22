package winpath

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// FFmpeg may come from the user's tools directory or PATH. Never pass the
// GUI's administrator token on to a decoder or an external monitoring tool.
func StartTool(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	current := windows.GetCurrentProcessToken()
	if current.IsElevated() {
		user, err := current.GetLinkedToken()
		if err != nil {
			return err
		}
		defer user.Close()
		if user.IsElevated() {
			return windows.ERROR_ACCESS_DENIED
		}
		cmd.SysProcAttr.Token = syscall.Token(user)
	}
	return cmd.Start()
}
