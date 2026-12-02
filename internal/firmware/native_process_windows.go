package firmware

import "os/exec"

// NativePrototypeProvider rejects Windows until packaging/process-tree cleanup
// is implemented and checked there. Do not imply support from cross-compilation.
func configureNativeProcess(cmd *exec.Cmd) {}
