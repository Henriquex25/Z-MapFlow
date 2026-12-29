package resetbootloader

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEraseResultControlsBootloaderAndUsesActualLinkerWrapper(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("host C compiler unavailable")
	}
	for _, path := range []string{"module/reset_bootloader.c", "testdata/runtime.h", "testdata/erase.c", "testdata/reset_test.c"} {
		if _, err := os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}
	stubs := t.TempDir()
	for _, path := range []string{"zephyr/kernel.h", "zephyr/init.h", "zephyr/sys/reboot.h", "zephyr/logging/log.h", "zephyr/retention/bootmode.h"} {
		path = filepath.Join(stubs, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#include <runtime.h>\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, retention := range []int{0, 1} {
		t.Run(fmt.Sprint(retention), func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "reset-test")
			args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", "-Wno-unused-parameter", "-Wno-unused-variable", fmt.Sprintf("-DCONFIG_RETENTION_BOOT_MODE=%d", retention), "-I" + stubs, "-Itestdata", "-Imodule", "testdata/reset_test.c", "testdata/erase.c", "-Wl,--wrap=zmk_settings_erase", "-o", bin}
			if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, out)
			}
			if out, err := exec.Command(bin).CombinedOutput(); err != nil {
				t.Fatalf("reset: %v\n%s", err, out)
			}
		})
	}
}
