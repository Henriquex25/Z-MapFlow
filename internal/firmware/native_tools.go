package firmware

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func nativePython(root string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(root, "python.exe")
	}
	return filepath.Join(root, "bin", "python")
}

func nativeUnpack(root string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(root, "Scripts", "conda-unpack-script.py")
	}
	return filepath.Join(root, "bin", "conda-unpack")
}

func nativeBinDirs(root string) []string {
	if runtime.GOOS == "windows" {
		return []string{root, filepath.Join(root, "Library", "bin"), filepath.Join(root, "Scripts"), filepath.Join(root, "Library", "usr", "bin"), filepath.Join(root, "Library", "mingw64", "bin"), filepath.Join(root, "Library", "mingw-w64", "bin"), filepath.Join(root, "tools", "dtc", "usr", "bin")}
	}
	return []string{filepath.Join(root, "bin")}
}

func nativeTool(root, name string) (string, error) {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, dir := range nativeBinDirs(root) {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, nil
		}
	}
	return "", fmt.Errorf("missing native tool %s inside %s", name, root)
}
