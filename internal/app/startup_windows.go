package app

import (
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/windows"
)

const adminLaunch = "--admin-launch"

// Only relay our own startup state. MyGo consumes its login flag before main.
func adminArgs(pid int, login bool) string {
	args := adminLaunch + " " + strconv.Itoa(pid)
	if login {
		args += " --mygo-opened-at-login"
	}
	return args
}

func elevate(login bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("runas"), windows.StringToUTF16Ptr(exe),
		windows.StringToUTF16Ptr(adminArgs(os.Getpid(), login)), windows.StringToUTF16Ptr(filepath.Dir(exe)), windows.SW_SHOWNORMAL)
}

// The original process owns MyGo's lock while Windows asks for consent.
// Wait for its exit before the new process attempts to activate an instance.
func waitForLauncher() bool {
	if len(os.Args) != 3 || os.Args[1] != adminLaunch {
		return false
	}
	pid, err := strconv.ParseUint(os.Args[2], 10, 32)
	// The UAC broker may be reported as the parent. The original PID is
	// supplied explicitly and only used for a bounded wait.
	os.Args = os.Args[:1]
	if err == nil && pid != 0 && int(pid) != os.Getpid() {
		if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)); err == nil {
			defer windows.CloseHandle(h)
			windows.WaitForSingleObject(h, 5000)
		}
	}
	return true
}

func requestElevation(enabled, elevated, relaunched, login bool, launch func(bool) error) (quit, declined bool) {
	if !enabled || elevated {
		return false, false
	}
	if relaunched || launch(login) != nil {
		return false, true
	}
	return true, false
}
