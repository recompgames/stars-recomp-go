package netplay

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps Windows from opening a console for the program.
func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
