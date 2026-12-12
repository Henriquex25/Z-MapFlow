package firmware

// This provider runs the experimental integrated compiler with private tools.
// Docker remains available. See docs/native-build-prototype.md.
import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/project"
	"z-mapflow/internal/storage"
)

type NativePrototypeProvider struct {
	BundleRoot string
	CacheRoot  string
	BuildRoot  string
	managed    *nativeenv.Installed
	lease      *nativeenv.Lease
}

type nativeBundle = nativeenv.Bundle

func (n NativePrototypeProvider) Run(ctx context.Context, dir string, p models.Project, plugin models.Plugin, log func(string)) error {
	// Only platforms with a dedicated producer are eligible for this experiment.
	if (runtime.GOOS != "linux" && runtime.GOOS != "windows") || runtime.GOARCH != "amd64" {
		return fmt.Errorf("native prototype currently supports Linux/Windows amd64 only")
	}
	root, err := filepath.Abs(n.BundleRoot)
	if err != nil {
		return err
	}
	cache, err := filepath.Abs(n.CacheRoot)
	if err != nil {
		return err
	}
	if n.BundleRoot == "" || n.CacheRoot == "" || cache == root || strings.HasPrefix(cache+string(os.PathSeparator), root+string(os.PathSeparator)) {
		return fmt.Errorf("provide separate bundle and cache directories")
	}
	if n.managed == nil && (strings.IndexFunc(root+cache, unicode.IsSpace) >= 0 || strings.ContainsAny(root+cache, ";")) {
		return fmt.Errorf("pinned Zephyr does not support whitespace/semicolons in build paths; use bundle/cache paths without spaces (CLI: --cache PATH). Project/output folders may contain spaces")
	}
	manifestPath := filepath.Join(root, "bundle.json")
	workspace, sdk, runtimeSource := filepath.Join(root, "sources"), filepath.Join(root, "sdk"), filepath.Join(root, "runtime")
	if n.managed != nil {
		manifestPath = n.managed.Manifest
		workspace, sdk, runtimeSource = n.managed.Components["sources"], n.managed.Components["sdk"], n.managed.Components["runtime"]
		if !nativeenv.CompilerPathCompatible(cache) || !nativeenv.CompilerPathCompatible(workspace) || !nativeenv.CompilerPathCompatible(sdk) {
			return fmt.Errorf("managed compiler paths are incompatible")
		}
	}
	buildRoot := n.BuildRoot
	if buildRoot == "" {
		buildRoot = filepath.Join(cache, "build")
	}
	if n.managed != nil && !nativeenv.CompilerBuildPathCompatible(buildRoot) {
		return fmt.Errorf("managed compiler output path leaves insufficient room for generated dependencies")
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read native bundle: %w", err)
	}
	var manifest nativeBundle
	if err = json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	toolchain, hashErr := hex.DecodeString(manifest.ToolchainID)
	if manifest.Schema != 1 || manifest.Platform != runtime.GOOS+"/"+runtime.GOARCH || manifest.ZMKRevision != plugin.ZMKRevision || len(plugin.Modules) != 0 || hashErr != nil || len(toolchain) != 32 {
		return fmt.Errorf("native bundle does not match platform, ZMK revision or plugin modules")
	}
	if err := nativeProjectModules(p, plugin); err != nil {
		return err
	}
	variant, err := project.Variant(p, plugin)
	if err != nil {
		return err
	}
	if len(manifest.Boards) > 0 {
		for _, target := range variant.Targets {
			found := false
			for _, board := range manifest.Boards {
				found = found || board == target.Board
			}
			if !found {
				return fmt.Errorf("native package has no support for board %s", target.Board)
			}
		}
	}
	if err = os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	// Managed builds already hold an OS lease inherited by their supervisors.
	// Only the legacy direct CLI needs the older directory lock.
	if n.lease == nil {
		lock := filepath.Join(cache, ".native-lock")
		if err = os.Mkdir(lock, 0700); err != nil {
			return fmt.Errorf("native workspace is locked; if interrupted, verify no build is running before removing %s: %w", lock, err)
		}
		defer os.Remove(lock)
	}
	state := filepath.Join(cache, "state")
	for _, sub := range []string{"home", "tmp", "cache", "config"} {
		if err = os.MkdirAll(filepath.Join(state, sub), 0700); err != nil {
			return err
		}
	}
	// Prepared sources remain read-only and shared. Only runtime relocation and
	// generated build files need a writable cache; do not duplicate all Zephyr HALs.
	identity := string(data) + "\n" + root
	runtimeRoot := filepath.Join(cache, "runtime")
	python := nativePython(runtimeRoot)
	env := nativeEnvironmentSDK(sdk, runtimeRoot, workspace, state)
	runtimeStamp := filepath.Join(cache, ".runtime-ready")
	previous, stampErr := os.ReadFile(runtimeStamp)
	ready := stampErr == nil && string(previous) == identity+"\n"+cache
	if !ready {
		if n.lease != nil {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := n.lease.ResetRuntime(cache); err != nil {
				return err
			}
		} else {
			if stampErr == nil {
				return fmt.Errorf("native runtime belongs to another bundle or location; choose a new cache directory")
			}
			if _, e := os.Stat(runtimeRoot); !os.IsNotExist(e) {
				return fmt.Errorf("incomplete native runtime; choose a new cache directory")
			}
		}
		log("ZMAPFLOW_STAGE:cache")
		log("Preparing private runtime at its final installation path…")
		if err = copyNativeTree(ctx, runtimeSource, runtimeRoot); err != nil {
			return err
		}
		unpack := exec.CommandContext(ctx, python, "-I", "-B", "-X", "utf8", nativeUnpack(runtimeRoot))
		unpack.Env = env
		if n.lease != nil {
			n.lease.Attach(unpack)
		}
		if err = nativeStream(unpack, log); err != nil {
			return fmt.Errorf("relocate private runtime: %w", err)
		}
		if err = storage.AtomicWrite(runtimeStamp, []byte(identity+"\n"+cache)); err != nil {
			return err
		}
	}
	tools := map[string]string{}
	for _, name := range []string{"cmake", "ninja", "git", "gperf", "dtc"} {
		tools[name], err = nativeTool(runtimeRoot, name)
		if err != nil {
			return err
		}
	}
	gcc := "arm-zephyr-eabi-gcc"
	if runtime.GOOS == "windows" {
		gcc += ".exe"
	}
	for _, path := range []string{python, filepath.Join(sdk, "arm-zephyr-eabi", "bin", gcc)} {
		if info, e := os.Stat(path); e != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode()&0111 == 0) {
			return fmt.Errorf("missing executable in native bundle: %s", path)
		}
	}
	job, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	// The pinned Zephyr normalizes spaces into list separators in devicetree
	// paths. Keep compiler inputs in the dedicated safe cache; user-facing job
	// folders and exported projects can still contain spaces/non-ASCII characters.
	config := filepath.Join(cache, "config")
	if err = os.RemoveAll(config); err != nil {
		return err
	}
	if err = copyNativeTree(ctx, filepath.Join(job, "config"), config); err != nil {
		return err
	}
	run := func(args ...string) error {
		cmd := exec.CommandContext(ctx, python, args...)
		cmd.Dir, cmd.Env = workspace, env
		cmd.WaitDelay = 5 * time.Second
		if n.lease != nil {
			n.lease.Attach(cmd)
		}
		return nativeStream(cmd, log)
	}
	// Refuse an accidentally substituted source checkout. No network or west update.
	git := exec.CommandContext(ctx, tools["git"], "-C", filepath.Join(workspace, "zmk"), "rev-parse", "HEAD")
	git.Env = env
	if n.lease != nil {
		n.lease.Attach(git)
	}
	out, err := git.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != plugin.ZMKRevision {
		return fmt.Errorf("native ZMK source revision does not match the plugin: %s (%v)", out, err)
	}
	if err = run("-I", "-B", "-X", "utf8", "-m", "west", "--version"); err != nil {
		return err
	}
	for _, target := range variant.Targets {
		if err = ctx.Err(); err != nil {
			return err
		}
		log("ZMAPFLOW_STAGE:" + target.ID)
		args := targetBuildArgs(p, variant, target, filepath.ToSlash(config))
		for i := 1; i < len(args) && args[i] != "--"; i++ {
			switch args[i-1] {
			case "-s":
				args[i] = filepath.ToSlash(filepath.Join(workspace, "zmk", "app"))
			case "-d":
				args[i] = filepath.ToSlash(filepath.Join(buildRoot, variant.ID, target.ID))
			}
		}
		args = append([]string{"-I", "-B", "-X", "utf8", "-m", "west"}, args[1:]...)
		args = append(args, "-DZephyr_DIR="+filepath.ToSlash(filepath.Join(workspace, "zephyr", "share", "zephyr-package", "cmake")), "-DPYTHON_EXECUTABLE="+filepath.ToSlash(python), "-DCMAKE_MAKE_PROGRAM="+filepath.ToSlash(tools["ninja"]), "-DDTC="+filepath.ToSlash(tools["dtc"]))
		// Windows' LOCALAPPDATA/.cache probe can fall back to ZEPHYR_BASE/.cache.
		// Always keep toolchain capability probes outside immutable components.
		args = append(args, "-DUSER_CACHE_DIR="+filepath.ToSlash(filepath.Join(state, "cache", "zephyr")))
		// In Docker the generated config is the west manifest project, so Zephyr
		// discovers its module automatically. Here the prepared workspace has a
		// separate manifest: register the generated module explicitly.
		if _, err := os.Stat(filepath.Join(config, "zephyr", "module.yml")); err == nil {
			args = append(args, "-DZMK_EXTRA_MODULES="+filepath.ToSlash(config))
		}
		buildErr := run(args...)
		configuration := filepath.Join(buildRoot, variant.ID, target.ID, "zephyr", ".config")
		if info, statErr := os.Stat(configuration); statErr == nil && info.Mode().IsRegular() {
			configDir := filepath.Join(dir, "native-configs")
			captureErr := os.MkdirAll(configDir, 0700)
			if captureErr == nil {
				captureErr = copyNativeFile(configuration, filepath.Join(configDir, target.ID+".config"), 0600)
			}
			if captureErr != nil {
				log("Could not preserve native effective configuration: " + captureErr.Error())
			}
		}
		if err = buildErr; err != nil {
			return fmt.Errorf("native target %s: %w", target.ID, err)
		}
		source := filepath.Join(buildRoot, variant.ID, target.ID, "zephyr", "zmk.uf2")
		if err = copyNativeFile(source, filepath.Join(dir, "artifacts", target.Artifact), 0600); err != nil {
			return err
		}
	}
	return nil
}

func nativeProjectModules(p models.Project, plugin models.Plugin) error {
	if len(plugin.Modules) != 0 {
		return fmt.Errorf("external plugin modules need native packaging support")
	}
	// These initial runtimes intentionally contain only the tools exercised by
	// the prototype. Studio's nanopb generator additionally needs protobuf/protoc.
	flags := map[string]string{}
	for _, config := range []string{plugin.Config, p.ExtraConfig} {
		for _, line := range strings.Split(config, "\n") {
			if match := configUnset.FindStringSubmatch(line); len(match) > 1 {
				flags[match[1]] = "n"
				continue
			}
			if configAssignment.MatchString(line) {
				name, value, _ := strings.Cut(line, "=")
				value, _, _ = strings.Cut(value, "#")
				flags[strings.TrimSpace(name)] = strings.TrimSpace(value)
			}
		}
	}
	protocolTools := func(name, value string) bool {
		if name != "CONFIG_ZMK_STUDIO" && name != "CONFIG_ZMK_STUDIO_RPC" && name != "CONFIG_NANOPB" {
			return false
		}
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "y", "m", "1", "on", "true":
			return true
		}
		return false
	}
	for name, value := range flags {
		if protocolTools(name, value) {
			return fmt.Errorf("The integrated compiler does not yet support ZMK Studio or nanopb builds. Use Docker.")
		}
	}
	for _, settings := range p.BuildTargets {
		for _, arg := range settings.CMakeArgs {
			name, value, _ := strings.Cut(strings.TrimPrefix(arg, "-D"), "=")
			name, _, _ = strings.Cut(name, ":")
			if protocolTools(name, value) {
				return fmt.Errorf("The integrated compiler does not yet support ZMK Studio or nanopb builds. Use Docker.")
			}
			if name == "ZMK_EXTRA_MODULES" {
				return fmt.Errorf("native prototype only supports the generated support module; external module paths need packaging support")
			}
		}
	}
	return nil
}

// No inherited PATH, Python, CMake, Zephyr or compiler settings. This isolates
// dependencies, not process permissions: this is not a security sandbox.
func nativeEnvironment(root, runtimeRoot, workspace, state string) []string {
	return nativeEnvironmentSDK(filepath.Join(root, "sdk"), runtimeRoot, workspace, state)
}

func nativeEnvironmentSDK(sdk, runtimeRoot, workspace, state string) []string {
	env := []string{
		"PATH=" + strings.Join(nativeBinDirs(runtimeRoot), string(os.PathListSeparator)),
		"LD_LIBRARY_PATH=" + filepath.Join(runtimeRoot, "lib"),
		"HOME=" + filepath.Join(state, "home"),
		"TMPDIR=" + filepath.Join(state, "tmp"),
		"XDG_CACHE_HOME=" + filepath.Join(state, "cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(state, "config"),
		"LANG=C.UTF-8", "LC_ALL=C.UTF-8", "PYTHONNOUSERSITE=1", "PYTHONDONTWRITEBYTECODE=1",
		"PYTHONUTF8=1", "PYTHONIOENCODING=utf-8",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0",
		"WEST_CONFIG_SYSTEM=/dev/null", "WEST_CONFIG_GLOBAL=/dev/null",
		"ZEPHYR_BASE=" + filepath.ToSlash(filepath.Join(workspace, "zephyr")),
		"ZEPHYR_TOOLCHAIN_VARIANT=zephyr",
		"ZEPHYR_SDK_INSTALL_DIR=" + filepath.ToSlash(sdk),
		"CMAKE_GENERATOR=Ninja",
		"CMAKE_BUILD_PARALLEL_LEVEL=2",
		"CCACHE_DISABLE=1",
	}
	if runtime.GOOS == "windows" {
		system := os.Getenv("SystemRoot")
		// OS shell/runtime only, without inheriting developer-tool PATH entries.
		env[0] += string(os.PathListSeparator) + filepath.Join(system, "System32")
		env = append(env, "SystemRoot="+system, "WINDIR="+system, "COMSPEC="+filepath.Join(system, "System32", "cmd.exe"), "USERPROFILE="+filepath.Join(state, "home"), "LOCALAPPDATA="+filepath.Join(state, "cache"), "APPDATA="+filepath.Join(state, "config"), "TEMP="+filepath.Join(state, "tmp"), "TMP="+filepath.Join(state, "tmp"), "GIT_CONFIG_GLOBAL=NUL", "WEST_CONFIG_SYSTEM=NUL", "WEST_CONFIG_GLOBAL=NUL")
	}
	return env
}

func copyNativeTree(ctx context.Context, source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		to := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.MkdirAll(to, 0700)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			// Trusted producer inputs must still not link outside their source tree.
			resolved := filepath.Clean(filepath.Join(filepath.Dir(rel), link))
			if filepath.IsAbs(link) || resolved == ".." || strings.HasPrefix(resolved, ".."+string(os.PathSeparator)) {
				return fmt.Errorf("external native source symlink: %s", path)
			}
			return os.Symlink(link, to)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported native source file: %s", path)
		}
		return copyNativeFile(path, to, info.Mode().Perm())
	})
}

func copyNativeFile(source, destination string, mode os.FileMode) (err error) {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer func() {
		if e := out.Close(); err == nil {
			err = e
		}
	}()
	_, err = io.Copy(out, in)
	return err
}
