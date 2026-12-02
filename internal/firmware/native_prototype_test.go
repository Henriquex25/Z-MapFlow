package firmware

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"z-mapflow/internal/models"
)

func TestNativeDoesNotSilentlyReplaceUserModules(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux prototype preflight")
	}
	r, p := fixture(t)
	d, _ := r.Get(p.PluginID)
	plugin := d.Descriptor()
	root := t.TempDir()
	data, _ := json.Marshal(nativeBundle{Schema: 1, Platform: "linux/amd64", ZMKRevision: plugin.ZMKRevision, ToolchainID: strings.Repeat("ab", 32)})
	if err := os.WriteFile(filepath.Join(root, "bundle.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"-DZMK_EXTRA_MODULES=/user/module", "-DZMK_EXTRA_MODULES:PATH=/user/module"} {
		p.BuildTargets = []models.BuildTarget{{TargetID: "left", CMakeArgs: []string{arg}}}
		cache := filepath.Join(t.TempDir(), "untouched")
		provider := NativePrototypeProvider{BundleRoot: root, CacheRoot: cache}
		err := provider.Run(context.Background(), t.TempDir(), p, plugin, func(string) {})
		if err == nil || !strings.Contains(err.Error(), "external module paths") {
			t.Fatalf("silently replaced %s: %v", arg, err)
		}
		if _, err := os.Stat(cache); !os.IsNotExist(err) {
			t.Fatal("unsupported module path touched the cache", err)
		}
	}
}

func TestNativeRejectsIncompatibleBundleBeforePreparingCache(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux prototype manifest preflight")
	}
	r, p := fixture(t)
	d, _ := r.Get(p.PluginID)
	plugin := d.Descriptor()
	for _, manifest := range []nativeBundle{
		{Schema: 2, Platform: "linux/amd64", ZMKRevision: plugin.ZMKRevision, ToolchainID: strings.Repeat("ab", 32)},
		{Schema: 1, Platform: "windows/amd64", ZMKRevision: plugin.ZMKRevision, ToolchainID: strings.Repeat("ab", 32)},
		{Schema: 1, Platform: "linux/amd64", ZMKRevision: "other-revision", ToolchainID: strings.Repeat("ab", 32)},
		{Schema: 1, Platform: "linux/amd64", ZMKRevision: plugin.ZMKRevision, ToolchainID: "invalid-identity"},
	} {
		root := t.TempDir()
		data, _ := json.Marshal(manifest)
		if err := os.WriteFile(filepath.Join(root, "bundle.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		cache := filepath.Join(t.TempDir(), "untouched")
		provider := NativePrototypeProvider{BundleRoot: root, CacheRoot: cache}
		if err := provider.Run(context.Background(), t.TempDir(), p, plugin, func(string) {}); err == nil {
			t.Fatal("accepted incompatible native bundle")
		}
		if _, err := os.Stat(cache); !os.IsNotExist(err) {
			t.Fatal("incompatible bundle touched the cache", err)
		}
	}
}

func TestNativeEnvironmentDoesNotInheritHostTools(t *testing.T) {
	t.Setenv("PATH", "/external/tools")
	t.Setenv("PYTHONPATH", "/external/python")
	t.Setenv("ZEPHYR_SDK_INSTALL_DIR", "/external/sdk")
	t.Setenv("CMAKE_PREFIX_PATH", "/external/cmake")
	env := strings.Join(nativeEnvironment("/bundle", "/private-runtime", "/workspace", "/private-state"), "\n")
	for _, forbidden := range []string{"/external/", "PYTHONPATH=", "CMAKE_PREFIX_PATH="} {
		if strings.Contains(env, forbidden) {
			t.Fatalf("inherited host setting %q: %s", forbidden, env)
		}
	}
	for _, want := range []string{"PATH=/private-runtime/bin", "HOME=/private-state/home", "ZEPHYR_SDK_INSTALL_DIR=/bundle/sdk"} {
		if runtime.GOOS != "windows" && !strings.Contains(env, want) {
			t.Fatalf("missing private setting %s", want)
		}
	}
}

func TestNativeRejectsBoardOutsideThinSDKBeforePreparingCache(t *testing.T) {
	if (runtime.GOOS != "linux" && runtime.GOOS != "windows") || runtime.GOARCH != "amd64" {
		t.Skip("native prototype preflight")
	}
	r, p := fixture(t)
	d, _ := r.Get(p.PluginID)
	plugin := d.Descriptor()
	root := t.TempDir()
	manifest := nativeBundle{Schema: 1, Platform: runtime.GOOS + "/amd64", ZMKRevision: plugin.ZMKRevision, ToolchainID: strings.Repeat("ab", 32), Boards: []string{"another_board"}}
	data, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(root, "bundle.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(t.TempDir(), "untouched")
	err := (NativePrototypeProvider{BundleRoot: root, CacheRoot: cache}).Run(context.Background(), t.TempDir(), p, plugin, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "no support for board") {
		t.Fatalf("unsupported board was not rejected: %v", err)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatal("unsupported board touched the cache", err)
	}
}

func TestNativeArgsPreservePathsAndLiteralParameters(t *testing.T) {
	r, p := fixture(t)
	d, _ := r.Get(p.PluginID)
	plugin := d.Descriptor()
	v := plugin.Variants[0]
	config := "/private/João's keyboard $(example)/config"
	args := targetBuildArgs(p, v, v.Targets[0], config)
	found := false
	for _, arg := range args {
		if arg == "-DZMK_CONFIG="+config {
			found = true
		}
		if strings.Contains(arg, "/workspace/config") {
			t.Fatal("native arguments retained a container path")
		}
	}
	if !found {
		t.Fatalf("path was not passed as one literal argument: %q", args)
	}
}

func TestNativeCopyRejectsExternalLinksAndHonorsCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("first prototype uses POSIX source trees")
	}
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "tool"), []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../outside", filepath.Join(source, "external")); err != nil {
		t.Fatal(err)
	}
	if err := copyNativeTree(context.Background(), source, filepath.Join(t.TempDir(), "copy")); err == nil {
		t.Fatal("source symlink escaped the private tree")
	}
	if err := os.Remove(filepath.Join(source, "external")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("tool", filepath.Join(source, "internal")); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "copy")
	if err := copyNativeTree(context.Background(), source, destination); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(destination, "internal")); err != nil || info.Mode()&0100 == 0 {
		t.Fatal("copy lost internal links or executable permission", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := copyNativeTree(ctx, source, filepath.Join(t.TempDir(), "copy")); err != context.Canceled {
		t.Fatalf("cancelled copy: %v", err)
	}
}

func TestNativeCancellationStopsDescendantsHoldingLogPipe(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux prototype process cleanup")
	}
	if _, err := os.Stat("/usr/bin/setsid"); err != nil {
		t.Skip("setsid is needed to exercise a separately grouped child")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Wait for both parent PID assignment and the child's setsid transition.
	// Merely echoing after fork can cancel before the child establishes its group.
	ready := filepath.Join(t.TempDir(), "child-ready")
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", `trap 'kill "$child"; wait "$child"; exit 1' TERM; /usr/bin/setsid /bin/sh -c 'echo ready > "$1"; exec /bin/sleep 30' child "$1" & child=$!; while [ ! -f "$1" ]; do /bin/sleep 0.01; done; echo started; wait`, "parent", ready)
	started := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- nativeStream(cmd, func(line string) {
			if line == "started" {
				started <- struct{}{}
			}
		})
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("helper did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled process succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a descendant survived and retained the log pipe")
	}
}
