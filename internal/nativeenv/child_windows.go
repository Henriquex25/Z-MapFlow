package nativeenv

import "os/exec"

// The native provider's kill-on-close Windows Job Object owns child lifetime.
func (l *Lease) Attach(cmd *exec.Cmd) {}
