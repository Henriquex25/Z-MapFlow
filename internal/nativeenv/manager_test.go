package nativeenv

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type fixtureServer struct {
	server *httptest.Server
	mu     sync.Mutex
	files  map[string][]byte
	hits   map[string]int
	ranges []string
	cut    bool
	cat    Catalog
	pin    string
}

func archiveBytes(t *testing.T, kind string, content []byte, extra []*tar.Header) ([]byte, int64) {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(gz)
	for _, header := range []*tar.Header{{Name: kind, Mode: 0700, Typeflag: tar.TypeDir}, {Name: kind + "/fixture", Mode: 0555, Size: int64(len(content)), Typeflag: tar.TypeReg}} {
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Size > 0 {
			writer.Write(content)
		}
	}
	size := int64(len(content))
	for _, header := range extra {
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Size > 0 {
			writer.Write(bytes.Repeat([]byte{'x'}, int(header.Size)))
			size += header.Size
		}
		if header.Typeflag == tar.TypeLink {
			size += int64(len(content))
		}
	}
	writer.Close()
	gz.Close()
	return buffer.Bytes(), size
}

func newFixture(t *testing.T) *fixtureServer {
	t.Helper()
	f := &fixtureServer{files: map[string][]byte{}, hits: map[string]int{}}
	provenance := []byte("pinned test tools\n")
	identity := digest(append(append([]byte("fixture.lock\x00"), provenance...), 0))
	bundle := Bundle{Schema: 1, Platform: HostPlatform(), ZMKRevision: strings.Repeat("a", 40), ToolchainID: identity, Boards: []string{"test_board"}, Profile: "nrf52840"}
	bundleBytes, _ := json.Marshal(bundle)
	f.files["bundle.json"], f.files["provenance/fixture.lock"] = bundleBytes, provenance
	f.cat = Catalog{Schema: 1, Profile: bundle.Profile, Platform: bundle.Platform, ZMKRevision: bundle.ZMKRevision, Boards: bundle.Boards}
	for _, kind := range []string{"runtime", "sdk", "sources"} {
		payload := make([]byte, 65536)
		rand.Read(payload)
		archive, size := archiveBytes(t, kind, payload, nil)
		sha := digest(archive)
		f.files[kind+".tar.gz"] = archive
		f.cat.Components = append(f.cat.Components, Component{Kind: kind, ID: kind + "-" + sha[:16], Archive: kind + ".tar.gz", SHA256: sha, DownloadBytes: int64(len(archive)), UnpackedBytes: size})
	}
	f.publish(t, "")
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		f.mu.Lock()
		f.hits[name]++
		if name == "runtime.tar.gz" {
			f.ranges = append(f.ranges, r.Header.Get("Range"))
		}
		data, ok := f.files[name]
		cut := f.cut && name == "runtime.tar.gz" && f.hits[name] == 1
		f.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		if cut {
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			w.Write(data[:len(data)/2])
			return
		}
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fixtureServer) publish(t *testing.T, suffix string) string {
	t.Helper()
	cat := f.cat
	cat.DescriptorFiles = nil
	for _, name := range []string{"bundle.json", "provenance/fixture.lock"} {
		data := f.files[name]
		cat.DescriptorFiles = append(cat.DescriptorFiles, Descriptor{Path: name, SHA256: digest(data), Bytes: int64(len(data))})
	}
	data, err := json.Marshal(cat)
	if err != nil {
		t.Fatal(err)
	}
	f.files["catalog"+suffix+".json"] = data
	f.pin = digest(data)
	return f.pin
}

func (f *fixtureServer) source() Source {
	return Source{URL: f.server.URL + "/catalog.json", SHA256: f.pin}
}
func (f *fixtureServer) counts() map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	result := map[string]int{}
	for k, v := range f.hits {
		result[k] = v
	}
	return result
}

func TestInstallOfflineReuseLeaseCleanupAndPortableMove(t *testing.T) {
	f := newFixture(t)
	manager := &Manager{Root: filepath.Join(t.TempDir(), "portable João"), AllowLoopbackHTTP: true}
	req := Requirement{Platform: HostPlatform(), ZMKRevision: f.cat.ZMKRevision, Boards: []string{"test_board"}}
	installed, err := manager.Install(context.Background(), f.source(), req, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal(err)
	}
	downloads, _ := os.ReadDir(filepath.Join(manager.Root, "downloads"))
	if len(downloads) != 0 {
		t.Fatal("successful install kept compressed downloads")
	}
	f.server.Close()
	if _, err := manager.Install(context.Background(), Source{SHA256: installed.ID}, req, false, nil); err != nil {
		t.Fatalf("installed environment requires network: %v", err)
	}
	lease, err := manager.Acquire(installed.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []func() error{manager.ClearCache, func() error { return manager.Remove(installed.ID) }, func() error { return manager.Verify(context.Background(), installed.ID) }} {
		if err := action(); !errors.Is(err, ErrBusy) {
			t.Fatalf("active lease was not protected: %v", err)
		}
	}
	lease.Close()
	os.MkdirAll(installed.Workspace, 0700)
	os.WriteFile(filepath.Join(installed.Workspace, "intermediate"), []byte("cached"), 0600)
	if err := manager.ClearCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(installed.Workspace); !os.IsNotExist(err) {
		t.Fatal("workspace not removed")
	}
	moved := manager.Root + " moved"
	if err := os.Rename(manager.Root, moved); err != nil {
		t.Fatal(err)
	}
	manager.Root = moved
	lease, err = manager.Acquire(installed.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if lease.Workspace == installed.Workspace || filepath.Base(lease.Workspace) == filepath.Base(installed.Workspace) {
		t.Fatal("moved portable installation reused a runtime with old absolute paths")
	}
	lease.Close()
	if err := manager.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.Remove(installed.ID); err != nil {
		t.Fatal(err)
	}
	status, err := manager.Inspect()
	if err != nil || len(status.Profiles) != 0 || len(status.Components) != 0 {
		t.Fatalf("removal did not collect unused components: %+v %v", status, err)
	}
}

func TestRepairDownloadsOnlyCorruptComponentAndResetsWorkspace(t *testing.T) {
	f := newFixture(t)
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	installed, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(installed.Components["sdk"], "fixture")
	os.Chmod(file, 0600)
	os.WriteFile(file, bytes.Repeat([]byte{'b'}, 65536), 0555)
	os.Chmod(file, 0555)
	if err := manager.Verify(context.Background(), installed.ID); err == nil {
		t.Fatal("same-size corruption was accepted")
	}
	os.MkdirAll(installed.Workspace, 0700)
	os.WriteFile(filepath.Join(installed.Workspace, "old-runtime"), []byte("stale"), 0600)
	before := f.counts()
	if _, err := manager.Install(context.Background(), f.source(), Requirement{}, true, nil); err != nil {
		t.Fatal(err)
	}
	after := f.counts()
	if after["sdk.tar.gz"] != before["sdk.tar.gz"]+1 || after["runtime.tar.gz"] != before["runtime.tar.gz"] || after["sources.tar.gz"] != before["sources.tar.gz"] {
		t.Fatalf("repair re-downloaded healthy components: %v -> %v", before, after)
	}
	if err := manager.Verify(context.Background(), installed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(installed.Workspace); !os.IsNotExist(err) {
		t.Fatal("repair reused a potentially corrupt/incomplete runtime copy")
	}
}

func TestInterruptedDownloadResumesAndCancelledInstallIsNotPublished(t *testing.T) {
	f := newFixture(t)
	f.cut = true
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	if _, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil); err == nil {
		t.Fatal("incomplete download succeeded")
	}
	if _, err := manager.Acquire(f.pin, Requirement{}); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("partial environment became visible: %v", err)
	}
	if _, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	ranges := append([]string{}, f.ranges...)
	f.mu.Unlock()
	if len(ranges) != 2 || ranges[0] != "" || !strings.HasPrefix(ranges[1], "bytes=") {
		t.Fatalf("download did not resume: %v", ranges)
	}
	other := &Manager{Root: filepath.Join(t.TempDir(), "cancelled"), AllowLoopbackHTTP: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := other.Install(ctx, f.source(), Requirement{}, false, func(p Progress) {
		if p.Stage == "download" {
			cancel()
		}
	})
	if err == nil {
		t.Fatal("cancelled install succeeded")
	}
	if _, err := other.Acquire(f.pin, Requirement{}); !errors.Is(err, ErrNotInstalled) {
		t.Fatal("cancelled install published a profile", err)
	}
}

func TestSharedComponentsSurviveRemovingAnotherVersion(t *testing.T) {
	f := newFixture(t)
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	first, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	before := f.counts()
	f.mu.Lock()
	var bundle Bundle
	json.Unmarshal(f.files["bundle.json"], &bundle)
	bundle.ZMKRevision = strings.Repeat("b", 40)
	f.cat.ZMKRevision = bundle.ZMKRevision
	f.files["bundle.json"], _ = json.Marshal(bundle)
	pin := f.publish(t, "-two")
	f.mu.Unlock()
	second, err := manager.Install(context.Background(), Source{URL: f.server.URL + "/catalog-two.json", SHA256: pin}, Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"runtime", "sdk", "sources"} {
		if f.counts()[kind+".tar.gz"] != before[kind+".tar.gz"] {
			t.Fatal("version installation duplicated a shared download")
		}
	}
	if err := manager.Remove(first.ID); err != nil {
		t.Fatal(err)
	}
	if err := manager.Verify(context.Background(), second.ID); err != nil {
		t.Fatal(err)
	}
	// A bad new SDK must not replace a working environment/version.
	f.mu.Lock()
	f.cat.Components[1].SHA256 = strings.Repeat("c", 64)
	f.cat.Components[1].ID = "sdk-" + strings.Repeat("c", 16)
	brokenPin := f.publish(t, "-broken")
	f.mu.Unlock()
	if _, err := manager.Install(context.Background(), Source{URL: f.server.URL + "/catalog-broken.json", SHA256: brokenPin}, Requirement{}, false, nil); err == nil {
		t.Fatal("corrupt new SDK was accepted")
	}
	if err := manager.Verify(context.Background(), second.ID); err != nil {
		t.Fatal("failed upgrade damaged the working environment", err)
	}
	if err := manager.PruneUnused(); err != nil {
		t.Fatal(err)
	}
	status, err := manager.Inspect()
	if err != nil || len(status.Components) != 3 || len(status.Profiles) != 1 {
		t.Fatal(status, err)
	}
}

func TestUnreferencedCompletedDownloadsCanBeInspectedAndPruned(t *testing.T) {
	f := newFixture(t)
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := manager.Install(ctx, f.source(), Requirement{}, false, func(p Progress) {
		if p.Component == "sdk" {
			cancel()
		}
	})
	if err == nil {
		t.Fatal("cancelled install succeeded")
	}
	status, err := manager.Inspect()
	if err != nil || len(status.Profiles) != 0 || len(status.Components) != 1 || status.Components[0].State != "unreferenced" {
		t.Fatalf("completed unused component is hidden: %+v %v", status, err)
	}
	if err := manager.PruneUnused(); err != nil {
		t.Fatal(err)
	}
	status, err = manager.Inspect()
	if err != nil || len(status.Components) != 0 {
		t.Fatal(status, err)
	}
}

func TestRejectsWrongPinPlatformBoardsAndUnmanagedRoot(t *testing.T) {
	f := newFixture(t)
	for _, test := range []struct {
		pin string
		req Requirement
	}{
		{strings.Repeat("0", 64), Requirement{}},
		{f.pin, Requirement{Platform: "unsupported/arch"}},
		{f.pin, Requirement{Boards: []string{"unsupported_board"}}},
		{f.pin, Requirement{ZMKRevision: strings.Repeat("b", 40)}},
	} {
		manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
		if _, err := manager.Install(context.Background(), Source{URL: f.source().URL, SHA256: test.pin}, test.req, false, nil); err == nil {
			t.Fatal("accepted incompatible metadata")
		}
	}
	if f.counts()["runtime.tar.gz"] != 0 {
		t.Fatal("incompatibility downloaded large components")
	}
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "personal.json"), []byte("keep"), 0600)
	manager := &Manager{Root: root}
	if err := manager.ClearCache(); err == nil {
		t.Fatal("adopted unrelated user directory")
	}
	if data, _ := os.ReadFile(filepath.Join(root, "personal.json")); string(data) != "keep" {
		t.Fatal("unrelated user file changed")
	}
}

func TestArchivesCannotEscapeOrWriteThroughSymlinks(t *testing.T) {
	for _, header := range []*tar.Header{
		{Name: "../outside", Mode: 0600, Typeflag: tar.TypeReg, Size: 1},
		{Name: "runtime/../../outside", Mode: 0600, Typeflag: tar.TypeReg, Size: 1},
		{Name: "runtime/escape", Typeflag: tar.TypeSymlink, Linkname: "../../outside"},
		{Name: "runtime/escape", Typeflag: tar.TypeLink, Linkname: "sdk/fixture"},
		{Name: "runtime/device", Typeflag: tar.TypeFifo},
	} {
		t.Run(header.Name, func(t *testing.T) {
			f := newFixture(t)
			archive, size := archiveBytes(t, "runtime", []byte("safe"), []*tar.Header{header})
			sha := digest(archive)
			f.files["runtime.tar.gz"] = archive
			f.cat.Components[0] = Component{Kind: "runtime", ID: "runtime-" + sha[:16], Archive: "runtime.tar.gz", SHA256: sha, DownloadBytes: int64(len(archive)), UnpackedBytes: size}
			f.publish(t, "")
			parent := t.TempDir()
			manager := &Manager{Root: filepath.Join(parent, "store"), AllowLoopbackHTTP: true}
			if _, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil); err == nil {
				t.Fatal("unsafe archive succeeded")
			}
			if _, err := os.Stat(filepath.Join(parent, "outside")); !os.IsNotExist(err) {
				t.Fatal("archive escaped its staging directory")
			}
		})
	}
}

func TestStoreLockHelper(t *testing.T) {
	if os.Getenv("ZMAPFLOW_ENV_LOCK_HELPER") == "" {
		return
	}
	if os.Getenv("ZMAPFLOW_ENV_LOCK_HELPER") == "inherited" {
		fmt.Println("locked")
		time.Sleep(time.Minute)
		return
	}
	manager := &Manager{Root: os.Getenv("ZMAPFLOW_ENV_STORE")}
	lease, err := manager.Acquire(os.Getenv("ZMAPFLOW_ENV_ID"), Requirement{})
	if err != nil {
		os.Exit(2)
	}
	defer lease.Close()
	if os.Getenv("ZMAPFLOW_ENV_LOCK_HELPER") == "workspace" {
		paths, err := lease.PrepareCompilerPaths(context.Background(), nil)
		if err != nil {
			os.Exit(3)
		}
		fmt.Println(paths.Cache)
		time.Sleep(time.Minute)
		return
	}
	fmt.Println("locked")
	time.Sleep(time.Minute)
}

func TestCompilerRetainsLeaseIfLauncherExits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses a kill-on-close Job Object")
	}
	f := newFixture(t)
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	installed, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := manager.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStoreLockHelper$")
	cmd.Env = append(os.Environ(), "ZMAPFLOW_ENV_LOCK_HELPER=inherited")
	lease.Attach(cmd)
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() || scanner.Text() != "locked" {
		t.Fatal("compiler helper not running")
	}
	// A process crash closes its descriptor without explicitly unlocking flock.
	lease.once.Do(func() { lease.file.Close() })
	if err := manager.Remove(installed.ID); !errors.Is(err, ErrBusy) {
		t.Fatal("compiler lost inherited lease", err)
	}
	cmd.Process.Kill()
	cmd.Wait()
	other, err := manager.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
}

func TestProcessExitReleasesLeaseWithoutStaleLock(t *testing.T) {
	f := newFixture(t)
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	installed, err := manager.Install(context.Background(), f.source(), Requirement{}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStoreLockHelper$")
	cmd.Env = append(os.Environ(), "ZMAPFLOW_ENV_LOCK_HELPER=1", "ZMAPFLOW_ENV_STORE="+manager.Root, "ZMAPFLOW_ENV_ID="+installed.ID)
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() || scanner.Text() != "locked" {
		t.Fatal("helper did not acquire lease")
	}
	if err := manager.Remove(installed.ID); !errors.Is(err, ErrBusy) {
		t.Fatal("cross-process removal was not blocked", err)
	}
	cmd.Process.Kill()
	cmd.Wait()
	lease, err := manager.Acquire(installed.ID, Requirement{})
	if err != nil {
		t.Fatal("crashed process left a stale lock", err)
	}
	lease.Close()
}

func TestInstallationReportsMeasuredVerificationAndExtraction(t *testing.T) {
	f := newFixture(t)
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	var samples []Progress
	if _, err := manager.Install(context.Background(), f.source(), Requirement{}, false, func(p Progress) { samples = append(samples, p) }); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"runtime", "sdk", "sources"} {
		for _, stage := range []string{"verify", "extract"} {
			partial, complete := false, false
			for _, p := range samples {
				if p.Component == kind && p.Stage == stage {
					partial = partial || (p.Bytes > 0 && p.Bytes < p.Total)
					complete = complete || (p.Total > 0 && p.Bytes == p.Total)
				}
			}
			if !partial || !complete {
				t.Fatalf("missing measured %s progress for %s", stage, kind)
			}
		}
	}
}

func TestExtractionCanBeCancelledAndRetriedWithoutRedownloadingArchive(t *testing.T) {
	f := newFixture(t)
	manager := &Manager{Root: filepath.Join(t.TempDir(), "store"), AllowLoopbackHTTP: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := manager.Install(ctx, f.source(), Requirement{}, false, func(p Progress) {
		if p.Stage == "extract" && p.Bytes > 0 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal("extraction ignored cancellation", err)
	}
	status, err := manager.Inspect()
	if err != nil || len(status.Profiles) != 0 {
		t.Fatal("cancelled extraction published a profile", status, err)
	}
	if _, err = manager.Install(context.Background(), f.source(), Requirement{}, false, nil); err != nil {
		t.Fatal(err)
	}
	if f.counts()["runtime.tar.gz"] != 1 {
		t.Fatal("retry fetched a complete retained archive again")
	}
}
