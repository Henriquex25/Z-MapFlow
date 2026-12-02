package main

import (
	"context"
	"encoding/json"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"z-mapflow/internal/compilation"
	"z-mapflow/internal/devices"
	"z-mapflow/internal/devices/lily58"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/project"
)

func compilerApp(t *testing.T, root string) *App {
	t.Helper()
	r, err := devices.NewRegistry(lily58.NewDevice())
	if err != nil {
		t.Fatal(err)
	}
	service, err := compilation.New(root)
	if err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	a.ctx = context.Background()
	a.registry = r
	a.compiler = service
	a.projects = &project.Service{Root: root, Registry: r}
	a.builds = &firmware.Manager{Root: root, Registry: r}
	t.Cleanup(func() { a.shutdown(context.Background()) })
	return a
}

func TestCompilerActionsCannotOverlapBuildOrFirmwareOperations(t *testing.T) {
	a := compilerApp(t, t.TempDir())
	p, _ := a.projects.New("lily58")
	a.operation.Lock()
	for _, f := range []func() error{
		func() error { return a.SetCompilationProvider("native", p) },
		func() error { return a.StartEnvironmentAction("install", p, false) },
		func() error { _, err := a.SaveAndBuild(p); return err },
		func() error { _, err := a.StartBuild(); return err },
	} {
		if err := f(); err == nil || !strings.Contains(err.Error(), "operation") {
			t.Fatal("operation was allowed", err)
		}
	}
	a.operation.Unlock()
	if _, err := os.Stat(filepath.Join(a.projects.Root, "project.json")); !os.IsNotExist(err) {
		t.Fatal("blocked build saved a project")
	}
}

func TestCompilerDownloadCancellationPrecedesProjectSaveAndWindowsDefaultsNo(t *testing.T) {
	a := compilerApp(t, t.TempDir())
	p, _ := a.projects.New("lily58")
	for i := range a.compiler.Packages {
		a.compiler.Packages[i].Published = true
	}
	if err := a.SetCompilationProvider("native", p); err != nil {
		t.Fatal(err)
	}
	a.downloadConfirmation = func(options runtime.MessageDialogOptions) (string, error) { return options.CancelButton, nil }
	if _, err := a.SaveAndBuild(p); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatal(err)
	}
	session, err := a.LoadProject()
	if err != nil || session.HasSaved || a.GetBuildStatus() != nil {
		t.Fatal("cancel changed saved project/build", session, err)
	}
	pack := &compilation.EnvironmentPackage{DownloadBytes: 607 << 20, UnpackedBytes: 2 << 30}
	_ = a.SetAppLanguage("pt-BR")
	options, yes := a.compilerDownloadQuestion("windows", pack)
	if yes != "Yes" || options.DefaultButton != "No" || !strings.Contains(options.Message, "607 MiB") || strings.Contains(options.Message, "{0}") {
		t.Fatal(options, yes)
	}
	options, yes = a.compilerDownloadQuestion("linux", pack)
	if yes != "Baixar e compilar" || options.DefaultButton != "Cancelar" {
		t.Fatal(options, yes)
	}
}

// Explicit integration test only: no personal app data, Docker, release or USB
// writes. CI injects the package it just produced; regular tests use fixed pins.
func TestDesktopIntegratedBuild(t *testing.T) {
	prepared := os.Getenv("ZMAPFLOW_NATIVE_PREPARED")
	if prepared == "" {
		t.Skip("set ZMAPFLOW_NATIVE_PREPARED to a staged package folder")
	}
	root := os.Getenv("ZMAPFLOW_NATIVE_TEST_ROOT")
	if root == "" {
		root = t.TempDir()
	}
	a := compilerApp(t, root)
	data, err := os.ReadFile(filepath.Join(prepared, "registry-entry.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pack compilation.EnvironmentPackage
	if err = json.Unmarshal(data, &pack); err != nil {
		t.Fatal(err)
	}
	a.compiler.Packages = []compilation.EnvironmentPackage{pack}
	p, err := a.projects.New("lily58")
	if err != nil {
		t.Fatal(err)
	}
	d, _ := a.registry.Get(p.PluginID)
	if err = a.compiler.Run(a.ctx, "install", prepared, p, d.Descriptor()); err != nil {
		t.Fatal(err)
	}
	if err = a.SetCompilationProvider("native", p); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	saved, err := a.SaveAndBuild(p)
	if err != nil {
		t.Fatal(err)
	}
	stage := ""
	deadline := time.Now().Add(20 * time.Minute)
	for b := a.GetBuildStatus(); b != nil && b.Status == "running"; b = a.GetBuildStatus() {
		if time.Now().After(deadline) {
			a.CancelBuild()
			t.Fatal("native build timed out")
		}
		if b.Stage != stage {
			stage = b.Stage
			t.Log(stage)
		}
		time.Sleep(500 * time.Millisecond)
	}
	b := a.GetBuildStatus()
	if b == nil || b.Status != "success" {
		t.Fatalf("build failed: %+v", b)
	}
	if b.Environment == nil || b.Environment.CatalogID != pack.ID || b.Environment.ToolchainID != pack.ToolchainID || len(b.Environment.Components) != 3 || b.Revision != saved.Revision || len(b.Artifacts) != 2 {
		t.Fatalf("wrong build provenance: %+v", b)
	}
	for _, artifact := range b.Artifacts {
		if _, _, _, err := a.builds.ArtifactPath(b.ID, artifact.TargetID); err != nil {
			t.Fatal(err)
		}
	}
	state, err := a.GetCompilationStatus(saved)
	if err != nil || state.Busy || state.Store.CacheBytes == 0 {
		t.Fatal(state, err)
	}
	t.Logf("desktop API native build: %.2fs; %s; artifacts=%d", time.Since(started).Seconds(), b.ID, len(b.Artifacts))
}
