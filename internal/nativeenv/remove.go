package nativeenv

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// Git/SDK archives can contain read-only files. Windows requires clearing that
// attribute before deletion. Never follow links out of the owned directory.
func removeTree(path string) error {
	if runtime.GOOS == "windows" {
		err := filepath.WalkDir(path, func(name string, d fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if d.Type().IsRegular() {
				return os.Chmod(name, 0600)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return os.RemoveAll(path)
}
