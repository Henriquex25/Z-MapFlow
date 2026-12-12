//go:build !windows

package nativeenv

import "os/exec"

// The compiler supervisor retains the flock even if the Go launcher crashes.
// ExtraFiles clears close-on-exec only for the child's duplicate descriptor.
func (l *Lease) Attach(cmd *exec.Cmd) {
	cmd.ExtraFiles = append(cmd.ExtraFiles, l.file)
	for _, external := range l.external {
		cmd.ExtraFiles = append(cmd.ExtraFiles, external.file)
	}
}
