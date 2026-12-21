package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"z-mapflow/internal/compilation"
	"z-mapflow/internal/devices"
	"z-mapflow/internal/devices/lily58"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/nativeenv"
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

func TestCompilerDownloadCancellationCanBeRetriedBeforeProjectSave(t *testing.T) {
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
	confirmations := 0
	a.downloadConfirmation = func(options runtime.MessageDialogOptions) (string, error) {
		confirmations++
		// Linux/Windows return canonical values, independent of translated labels.
		if goruntime.GOOS == "linux" || goruntime.GOOS == "windows" {
			return "Yes", nil
		}
		return options.Buttons[0], nil
	}
	for i := 0; i < 2; i++ {
		provider, err := a.buildProvider(p)
		if err != nil || provider == nil {
			t.Fatalf("confirmed retry %d rejected: %v", i+1, err)
		}
	}
	if confirmations != 2 {
		t.Fatalf("retries must each request consent: got %d", confirmations)
	}
}

func TestCompilerDownloadQuestionUsesNativePlatformResponses(t *testing.T) {
	a := compilerApp(t, t.TempDir())
	pack := &compilation.EnvironmentPackage{DownloadBytes: 607 << 20, UnpackedBytes: 2 << 30}
	_ = a.SetAppLanguage("pt-BR")
	for _, platform := range []string{"windows", "linux"} {
		options, yes := a.compilerDownloadQuestion(platform, pack)
		if yes != "Yes" || options.DefaultButton != "No" || options.CancelButton != "No" || !strings.Contains(options.Message, "607 MiB") || strings.Contains(options.Message, "{0}") {
			t.Fatal(platform, options, yes)
		}
	}
	options, yes := a.compilerDownloadQuestion("darwin", pack)
	if yes != "Baixar e compilar" || options.DefaultButton != "Cancelar" {
		t.Fatal(options, yes)
	}
}

func TestRestoredUnsupportedProjectCannotUsePreviouslySelectedIntegratedCompiler(t *testing.T) {
	root := t.TempDir()
	a := compilerApp(t, root)
	p, err := a.projects.New("lily58")
	if err != nil {
		t.Fatal(err)
	}
	p.ExtraConfig = "CONFIG_ZMK_STUDIO=y"
	saved, err := a.projects.Save(p)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(root, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The editor temporarily removes Studio without saving the project, then
	// independently persists the application-level compiler preference.
	editor := saved
	editor.ExtraConfig = ""
	if err = a.SetCompilationProvider("native", editor); err != nil {
		t.Fatal(err)
	}
	reopened := compilerApp(t, root)
	loaded, err := reopened.LoadProject()
	if err != nil {
		t.Fatal(err)
	}
	state, err := reopened.GetCompilationStatus(loaded.Project)
	if err != nil || state.Provider != "native" || !strings.Contains(state.Unsupported, "Studio") {
		t.Fatal(state, err)
	}
	if _, err = reopened.StartBuild(); err == nil || !strings.Contains(err.Error(), "Studio") {
		t.Fatal("restored project bypassed native validation", err)
	}
	if _, err = reopened.SaveAndBuild(loaded.Project); err == nil || !strings.Contains(err.Error(), "Studio") {
		t.Fatal("save/build bypassed native validation", err)
	}
	if reopened.GetBuildStatus() != nil {
		t.Fatal("an incompatible compiler or fallback was started")
	}
	after, err := os.ReadFile(filepath.Join(root, "project.json"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("blocked build changed the saved configuration", err)
	}
	if err = reopened.SetCompilationProvider("docker", loaded.Project); err != nil {
		t.Fatal("explicit Docker selection was blocked", err)
	}
}

// Explicit integration test only: no personal app data, Docker, release or USB
// writes. Local CI injects its fixture entry; the public smoke uses only the
// shipped registry. Regular tests skip these explicit, large-download runs.
func TestDesktopIntegratedBuild(t *testing.T) {
	testDesktopIntegratedBuild(t, nativeLocal)
}

func TestDesktopIntegratedDownloadBuild(t *testing.T) {
	testDesktopIntegratedBuild(t, nativeHTTPS)
}

func TestDesktopIntegratedPublicDownloadBuild(t *testing.T) {
	if os.Getenv("ZMAPFLOW_NATIVE_PUBLIC_PACKAGES") != "1" {
		t.Skip("explicit public-distribution test; set ZMAPFLOW_NATIVE_PUBLIC_PACKAGES=1")
	}
	testDesktopIntegratedBuild(t, nativePublic)
}

type nativeDesktopMode int

const (
	nativeLocal nativeDesktopMode = iota
	nativeHTTPS
	nativePublic
)

func testDesktopIntegratedBuild(t *testing.T, mode nativeDesktopMode) {
	download := mode != nativeLocal
	prepared := os.Getenv("ZMAPFLOW_NATIVE_PREPARED")
	if prepared == "" && mode != nativePublic {
		t.Skip("set ZMAPFLOW_NATIVE_PREPARED to a staged package folder")
	}
	root := os.Getenv("ZMAPFLOW_NATIVE_TEST_ROOT")
	if root == "" {
		root = t.TempDir()
	}
	profilePathTest := goruntime.GOOS == "windows" && mode == nativePublic && os.Getenv("ZMAPFLOW_NATIVE_WINDOWS_PROFILE") == "1"
	if profilePathTest {
		canonical, err := nativeenv.CanonicalPath(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(canonical) > 43 || len(canonical) == 42 {
			t.Fatal("Windows profile regression requires a shorter isolated test root")
		}
		root = canonical
		if len(root) < 43 {
			root = filepath.Join(root, strings.Repeat("p", 43-len(root)-1))
		}
	}
	a := compilerApp(t, root)
	var pack compilation.EnvironmentPackage
	if mode == nativePublic {
		for _, candidate := range a.compiler.Packages {
			if candidate.Platform == goruntime.GOOS+"/"+goruntime.GOARCH && candidate.Published {
				pack = candidate
				break
			}
		}
		if pack.ID == "" {
			t.Fatal("no published embedded package for this host; public smoke cannot use local overrides")
		}
	} else {
		data, err := os.ReadFile(filepath.Join(prepared, "registry-entry.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, &pack); err != nil {
			t.Fatal(err)
		}
	}
	var network *httptest.Server
	var requestsMu sync.Mutex
	requests := map[string]int{}
	if mode == nativeHTTPS {
		original, err := url.Parse(pack.Source.URL)
		if err != nil {
			t.Fatal(err)
		}
		files := http.FileServer(http.Dir(prepared))
		network = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestsMu.Lock()
			requests[r.URL.Path]++
			requestsMu.Unlock()
			files.ServeHTTP(w, r)
		}))
		defer network.Close()
		pack.Source.URL = network.URL + "/" + filepath.Base(original.Path)
		pack.Published = true
		client := network.Client()
		transport := client.Transport.(*http.Transport).Clone()
		roots, err := x509.SystemCertPool()
		if err != nil {
			t.Fatal(err)
		}
		roots.AddCert(network.Certificate())
		transport.TLSClientConfig.RootCAs = roots
		client.Transport = transport
		a.compiler.Environment.Client = client
	}
	a.compiler.Packages = []compilation.EnvironmentPackage{pack}
	p, err := a.projects.New("lily58")
	if err != nil {
		t.Fatal(err)
	}
	d, _ := a.registry.Get(p.PluginID)
	if !download {
		if err = a.compiler.Run(a.ctx, "install", prepared, p, d.Descriptor()); err != nil {
			t.Fatal(err)
		}
	}
	if err = a.SetCompilationProvider("native", p); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	consentCount := 0
	if download {
		a.downloadConfirmation = func(options runtime.MessageDialogOptions) (string, error) {
			consentCount++
			return options.Buttons[0], nil
		}
	}
	saved, err := a.SaveAndBuild(p)
	if err != nil {
		t.Fatal(err)
	}
	b := waitNativeDesktopBuild(t, a)
	var runtimeReadyTime time.Time
	if profilePathTest {
		data, err := os.ReadFile(filepath.Join(root, "builds", b.ID, "native-workspace.json"))
		if err != nil {
			t.Fatal(err)
		}
		var paths nativeenv.CompilerPaths
		if err := json.Unmarshal(data, &paths); err != nil {
			t.Fatal(err)
		}
		if len(paths.Cache) != 98 || !paths.Temporary || !nativeenv.CompilerBuildPathCompatible(paths.Build) || paths.Build == filepath.Join(paths.Cache, "build") {
			t.Fatal("Windows profile did not use short output paths and persistent runtime cache", paths)
		}
		if _, err := os.Stat(paths.Build); !os.IsNotExist(err) {
			t.Fatal("temporary compiler outputs were not cleaned", err)
		}
		ready, err := os.Stat(filepath.Join(paths.Cache, ".runtime-ready"))
		if err != nil {
			t.Fatal(err)
		}
		runtimeReadyTime = ready.ModTime()
		t.Logf("Windows profile regression: persistent runtime path=%d characters; short output root=%d characters", len(paths.Cache), len(paths.Build))
	}
	t.Logf("first installation/build: %.2fs", time.Since(started).Seconds())
	if download {
		if consentCount != 1 {
			t.Fatalf("first download consent count: %d", consentCount)
		}
		if mode == nativeHTTPS {
			requestsMu.Lock()
			archives := 0
			for name, count := range requests {
				if strings.HasSuffix(name, ".tar.gz") {
					archives++
					if count != 1 {
						t.Errorf("archive fetched %d times: %s", count, name)
					}
				}
			}
			if archives != 3 {
				t.Errorf("expected three archive downloads, got %d", archives)
			}
			t.Logf("HTTPS requests: %v", requests)
			requestsMu.Unlock()
			// An installed environment must remain usable without contacting the
			// host again or keeping any local-package preference.
			network.Close()
		}
		reopened := compilerApp(t, root)
		reopened.compiler.Packages = []compilation.EnvironmentPackage{pack}
		provider, _, installed, err := reopened.compiler.Provider(saved, d.Descriptor())
		if err != nil || !installed || provider == nil {
			t.Fatal("offline reuse failed", installed, err)
		}
		preferences, err := os.ReadFile(filepath.Join(root, "compilation.json"))
		if err != nil {
			t.Fatal(err)
		}
		var settings struct {
			LocalDirectories map[string]string `json:"localDirectories"`
		}
		if err = json.Unmarshal(preferences, &settings); err != nil || len(settings.LocalDirectories) != 0 {
			t.Fatal("automatic installation retained a local-package folder", err)
		}
		{
			reopened.compiler.Environment.Client = &http.Client{Transport: nativeOfflineTransport{}}
			reopened.downloadConfirmation = func(runtime.MessageDialogOptions) (string, error) {
				t.Error("installed environment requested another download")
				return "", fmt.Errorf("unexpected download")
			}
			if _, err = reopened.StartBuild(); err != nil {
				t.Fatal(err)
			}
			offline := waitNativeDesktopBuild(t, reopened)
			if len(offline.Artifacts) != 2 {
				t.Fatal("offline build did not produce two firmwares")
			}
			for _, artifact := range b.Artifacts {
				first, _, _, err := a.builds.ArtifactPath(b.ID, artifact.TargetID)
				if err != nil {
					t.Fatal(err)
				}
				next, _, _, err := reopened.builds.ArtifactPath(offline.ID, artifact.TargetID)
				if err != nil {
					t.Fatal(err)
				}
				before, err := os.ReadFile(first)
				if err != nil {
					t.Fatal(err)
				}
				after, err := os.ReadFile(next)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatal("offline firmware differs from first build", artifact.TargetID, err)
				}
			}
			if profilePathTest {
				data, err := os.ReadFile(filepath.Join(root, "builds", offline.ID, "native-workspace.json"))
				if err != nil {
					t.Fatal(err)
				}
				var paths nativeenv.CompilerPaths
				if err := json.Unmarshal(data, &paths); err != nil {
					t.Fatal(err)
				}
				ready, err := os.Stat(filepath.Join(paths.Cache, ".runtime-ready"))
				if err != nil || !ready.ModTime().Equal(runtimeReadyTime) {
					t.Fatal("offline build prepared the private runtime again", err)
				}
			}
			t.Log("automatic install and reopened offline build produced identical UF2s")
		}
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

type nativeOfflineTransport struct{}

func (nativeOfflineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("network disabled for the offline build test")
}

func waitNativeDesktopBuild(t *testing.T, a *App) *firmware.Build {
	t.Helper()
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
	return b
}
