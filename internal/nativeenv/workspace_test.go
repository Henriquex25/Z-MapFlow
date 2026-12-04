package nativeenv

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"z-mapflow/internal/storage"
)

func workspaceFixture(t *testing.T, root string) (*Manager, Installed) {
	t.Helper()
	f := newFixture(t)
	m := &Manager{Root: root, AllowLoopbackHTTP: true}
	installed, err := m.Install(context.Background(), f.source(), Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.server.Close()
	t.Cleanup(func() { removeTree(m.Root) })
	return m, installed
}

func TestCompilerViewHandlesUnicodeSpacesAndCleansUp(t *testing.T) {
	m, installed := workspaceFixture(t, filepath.Join(t.TempDir(), "portátil João; testes"))
	lease, err := m.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	paths, err := lease.PrepareCompilerPaths(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !paths.Temporary || !CompilerPathCompatible(paths.Cache) {
		t.Fatal("unsafe compiler path", paths)
	}
	for _, kind := range []string{"sdk", "sources"} {
		if !CompilerPathCompatible(paths.Components[kind]) {
			t.Fatal("unsafe input path", paths)
		}
		before, _ := os.ReadFile(filepath.Join(installed.Components[kind], "fixture"))
		after, err := os.ReadFile(filepath.Join(paths.Components[kind], "fixture"))
		if err != nil || string(before) != string(after) {
			t.Fatal("compiler view changed component bytes", err)
		}
	}
	view := filepath.Dir(paths.Cache)
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(view)
		if info.Mode().Perm() != 0700 {
			t.Fatal("temporary data is not private")
		}
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(view); !os.IsNotExist(err) {
		t.Fatal("temporary compiler view remained", err)
	}
	if err := m.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal("cleanup mutated installed files", err)
	}
	status, err := m.Inspect()
	if err != nil || status.PendingWorkspaces != 0 {
		t.Fatal(status, err)
	}
}

func TestCompatibleCompilerPathsKeepPersistentCache(t *testing.T) {
	bases := compatibleTempBases()
	if len(bases) == 0 {
		t.Skip("no compatible temp directory")
	}
	parent, err := os.MkdirTemp(bases[0], "zne-")
	if err != nil {
		t.Fatal(err)
	}
	defer removeTree(parent)
	m, installed := workspaceFixture(t, filepath.Join(parent, "e"))
	lease, err := m.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	paths, err := lease.PrepareCompilerPaths(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if paths.Cache != installed.Workspace || !CompilerBuildPathCompatible(paths.Build) {
		t.Fatal("persistent runtime cache was moved or outputs are unsafe", paths)
	}
	for _, kind := range []string{"runtime", "sdk", "sources"} {
		if paths.Components[kind] != installed.Components[kind] {
			t.Fatal("compatible tools were copied unnecessarily", kind)
		}
	}
	os.MkdirAll(filepath.Join(paths.Cache, "runtime"), 0700)
	os.WriteFile(filepath.Join(paths.Cache, "runtime/partial"), []byte("partial preparation"), 0600)
	os.WriteFile(filepath.Join(paths.Cache, ".runtime-ready"), []byte("stale location"), 0600)
	if err := lease.ResetRuntime(paths.Cache); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Cache, "runtime")); !os.IsNotExist(err) {
		t.Fatal("partial runtime not cleared")
	}
	if err := lease.ResetRuntime(installed.Components["runtime"]); err == nil {
		t.Fatal("runtime reset accepted a non-cache path")
	}
	lease.Close()
	if err := m.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal(err)
	}
}

func TestCancelledCompilerViewCanBePreparedAgainOffline(t *testing.T) {
	m, installed := workspaceFixture(t, filepath.Join(t.TempDir(), "cache com espaços"))
	lease, err := m.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, err = lease.PrepareCompilerPaths(ctx, func(Progress) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatal("preparation did not stop on cancellation", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	lease, err = m.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	if _, err := lease.PrepareCompilerPaths(context.Background(), nil); err != nil {
		t.Fatal("offline retry failed", err)
	}
}

func TestRecoveryDoesNotDeleteAnotherActivePortableCopyWorkspace(t *testing.T) {
	m, installed := workspaceFixture(t, filepath.Join(t.TempDir(), "original com espaços"))
	lease, err := m.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	paths, err := lease.PrepareCompilerPaths(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	other := &Manager{Root: filepath.Join(t.TempDir(), "copy")}
	if _, err := other.Inspect(); err != nil {
		t.Fatal(err)
	}
	external := lease.external[0]
	data, _ := os.ReadFile(external.journal)
	journalCopy := filepath.Join(other.Root, "tmp", filepath.Base(external.journal))
	os.WriteFile(journalCopy, data, 0600)
	status, err := other.Inspect()
	if err != nil || status.PendingWorkspaces != 1 {
		t.Fatal(status, err)
	}
	if err := other.ClearCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paths.Components["sdk"]); err != nil {
		t.Fatal("another store deleted the active workspace", err)
	}
	lease.Close()
	status, err = other.Inspect()
	if err != nil || status.PendingWorkspaces != 0 {
		t.Fatal("stale journal not recovered", status, err)
	}
}

func TestWorkspaceRecoveryRequiresMatchingOwner(t *testing.T) {
	m := &Manager{Root: filepath.Join(t.TempDir(), "store")}
	if _, err := m.Inspect(); err != nil {
		t.Fatal(err)
	}
	bases := compatibleTempBases()
	if len(bases) == 0 {
		t.Skip("no compatible temp base")
	}
	record := workspaceRecord{Schema: 1, Token: "1234567890abcdef1234567890abcdef", Profile: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	record.Path = filepath.Join(bases[0], "zmapflow-native-"+record.Token)
	if err := os.Mkdir(record.Path, 0700); err != nil {
		t.Skip("reserved negative-test directory exists")
	}
	defer removeTree(record.Path)
	os.WriteFile(filepath.Join(record.Path, "owner.json"), []byte(`{"owner":"somebody else"}`), 0600)
	os.WriteFile(filepath.Join(record.Path, "keep"), []byte("keep"), 0600)
	if err := storage.AtomicJSON(filepath.Join(m.Root, "tmp", "workspace-"+record.Token+".json"), record); err != nil {
		t.Fatal(err)
	}
	if err := m.ClearCache(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(record.Path, "keep")); string(data) != "keep" {
		t.Fatal("recovery deleted unowned contents")
	}
}

func TestInterruptedCleanupPreservesOwnershipForRetry(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("uses POSIX directory write permissions")
	}
	m, installed := workspaceFixture(t, filepath.Join(t.TempDir(), "limpeza interrompida"))
	lease, err := m.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	paths, err := lease.PrepareCompilerPaths(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	external := lease.external[0]
	external.file.Close()
	if err := os.Chmod(paths.Components["sdk"], 0500); err != nil {
		t.Fatal(err)
	}
	if err := cleanupWorkspace(external.record); err == nil {
		t.Fatal("cleanup unexpectedly removed a protected payload")
	}
	if _, err := os.Stat(filepath.Join(external.record.Path, "owner.json")); err != nil {
		t.Fatal("failed cleanup removed ownership evidence", err)
	}
	os.Chmod(paths.Components["sdk"], 0700)
	if err := lease.Close(); err != nil {
		t.Fatal("cleanup retry failed", err)
	}
	if _, err := os.Stat(external.record.Path); !os.IsNotExist(err) {
		t.Fatal("workspace remained after cleanup retry", err)
	}
}

func TestCanonicalPathResolvesAliasesBeforeCompatibilityCheck(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation can need Developer Mode")
	}
	parent := t.TempDir()
	physical := filepath.Join(parent, "caminho João com espaços")
	os.MkdirAll(physical, 0700)
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(physical, alias); err != nil {
		t.Fatal(err)
	}
	resolved, err := CanonicalPath(filepath.Join(alias, "future", "store"))
	if err != nil || CompilerPathCompatible(resolved) || resolved != filepath.Join(physical, "future", "store") {
		t.Fatal(resolved, err)
	}
}

func TestCrashedPreparationWorkspaceIsRecoveredOnNextOperation(t *testing.T) {
	m, installed := workspaceFixture(t, filepath.Join(t.TempDir(), "preparação interrompida"))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStoreLockHelper$")
	cmd.Env = append(os.Environ(), "ZMAPFLOW_ENV_LOCK_HELPER=workspace", "ZMAPFLOW_ENV_STORE="+m.Root, "ZMAPFLOW_ENV_ID="+installed.ID)
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatal("helper did not prepare a workspace")
	}
	cache := scanner.Text()
	if !CompilerPathCompatible(cache) {
		t.Fatal("unsafe child workspace", cache)
	}
	cmd.Process.Kill()
	cmd.Wait()
	status, err := m.Inspect()
	if err != nil || status.PendingWorkspaces != 0 {
		t.Fatal("crash recovery failed", status, err)
	}
	if _, err := os.Stat(filepath.Dir(cache)); !os.IsNotExist(err) {
		t.Fatal("orphan compiler workspace remained", err)
	}
}

func TestWindowsProfileUsesShortOutputsWithoutMovingToolsOrRuntimeCache(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows MAX_PATH regression")
	}
	bases := compatibleTempBases()
	if len(bases) == 0 {
		t.Fatal("no compatible temporary base")
	}
	parent, err := os.MkdirTemp(bases[0], "zne-")
	if err != nil {
		t.Fatal(err)
	}
	defer removeTree(parent)
	// Same installed-store length as C:\Users\Henrique\AppData\Roaming\z-mapflow\native-environments.
	if len(parent) >= 62 {
		t.Fatal("fixture parent must be short")
	}
	root := filepath.Join(parent, strings.Repeat("p", 63-len(parent)-1))
	m, installed := workspaceFixture(t, root)
	lease, err := m.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	if !CompilerPathCompatible(installed.Workspace) {
		t.Fatal("fixture must pass the old ASCII/length check")
	}
	dependency := filepath.FromSlash("zephyr/subsys/bluetooth/controller/ll_sw/nordic/CMakeFiles/subsys__bluetooth__controller__ll_sw__nordic.dir/hal/nrf5/radio/radio.c.obj.d")
	original := filepath.Join(installed.Workspace, "build", "nice_nano_v2", "right", dependency)
	if len(original) != 260 {
		t.Fatalf("fixture did not reproduce reported 260-character path: %d", len(original))
	}
	paths, err := lease.PrepareCompilerPaths(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !paths.Temporary || paths.Cache != installed.Workspace {
		t.Fatal("runtime cache was moved unnecessarily", paths)
	}
	for _, kind := range []string{"sdk", "sources", "runtime"} {
		if paths.Components[kind] != installed.Components[kind] {
			t.Fatal("installed tools copied unnecessarily", kind)
		}
	}
	for _, target := range []struct{ variant, side string }{{"nice_nano_v2", "right"}, {"nice_nano_v2_dongle", "dongle"}} {
		generated := filepath.Join(paths.Build, target.variant, target.side, dependency)
		if len(generated) >= 260 {
			t.Fatal("short output still exceeds GCC path budget", generated)
		}
	}
	os.MkdirAll(paths.Build, 0700)
	os.WriteFile(filepath.Join(paths.Build, "generated"), []byte("output"), 0600)
	os.MkdirAll(paths.Cache, 0700)
	os.WriteFile(filepath.Join(paths.Cache, "keep-runtime"), []byte("keep"), 0600)
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paths.Build); !os.IsNotExist(err) {
		t.Fatal("temporary outputs remained", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Cache, "keep-runtime")); err != nil {
		t.Fatal("cleanup removed persistent runtime", err)
	}
	if err := m.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal(err)
	}
}
