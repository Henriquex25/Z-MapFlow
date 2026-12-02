//go:build !windows

package nativeenv

import "os"

func mkdirPrivate(name string) error { return os.Mkdir(name, 0700) }
