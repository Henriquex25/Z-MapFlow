//go:build !windows

package firmware

import (
	"os/exec"
	"syscall"
)

func configureNativeProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Ninja may put compiler commands in separate groups. Let build tools handle
	// termination and clean those groups instead of killing the supervisors first.
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
}

func nativeStream(cmd *exec.Cmd, log func(string)) error {
	configureNativeProcess(cmd)
	return stream(cmd, log)
}
