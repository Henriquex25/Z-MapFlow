package compilation

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"z-mapflow/internal/devices"
	"z-mapflow/internal/devices/soflev2"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/project"
)

func hash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

func fixture(t *testing.T) (*Service, models.Project, models.Plugin, string) {
	t.Helper()
	r, _ := devices.NewRegistry(soflev2.NewDevice())
	d, _ := r.Get("sofle_v2")
	ps := project.Service{Root: t.TempDir(), Registry: r}
	p, err := ps.New("sofle_v2")
	if err != nil {
		t.Fatal(err)
	}
	resolved := firmware.BuildProfile(p, d.Descriptor())
	req, err := firmware.NativeRequirement(p, resolved)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	lock := []byte("private test toolchain")
	bundle := nativeenv.Bundle{Schema: 1, Platform: nativeenv.HostPlatform(), ZMKRevision: resolved.ZMKRevision, ToolchainID: hash(append(append([]byte("host.lock\x00"), lock...), 0)), Boards: req.Boards, Profile: "nrf52840"}
	cat := nativeenv.Catalog{Schema: 1, Platform: bundle.Platform, ZMKRevision: bundle.ZMKRevision, Boards: bundle.Boards, Profile: bundle.Profile}
	bundleBytes, _ := json.Marshal(bundle)
	for name, data := range map[string][]byte{"bundle.json": bundleBytes, "provenance/host.lock": lock} {
		flat := strings.ReplaceAll(name, "/", "-")
		if err := os.WriteFile(filepath.Join(dir, flat), data, 0600); err != nil {
			t.Fatal(err)
		}
		cat.DescriptorFiles = append(cat.DescriptorFiles, nativeenv.Descriptor{Path: name, Download: flat, SHA256: hash(data), Bytes: int64(len(data))})
	}
	for _, kind := range []string{"runtime", "sdk", "sources"} {
		var b bytes.Buffer
		gz := gzip.NewWriter(&b)
		tw := tar.NewWriter(gz)
		content := []byte("test " + kind)
		_ = tw.WriteHeader(&tar.Header{Name: kind + "/fixture", Mode: 0600, Size: int64(len(content)), Typeflag: tar.TypeReg})
		_, _ = tw.Write(content)
		_ = tw.Close()
		_ = gz.Close()
		data := b.Bytes()
		sha := hash(data)
		name := "test-" + kind + ".tar.gz"
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		cat.Components = append(cat.Components, nativeenv.Component{Kind: kind, ID: kind + "-" + sha[:16], Archive: name, SHA256: sha, DownloadBytes: int64(len(data)), UnpackedBytes: int64(len(content))})
	}
	data, _ := json.Marshal(cat)
	_ = os.WriteFile(filepath.Join(dir, "catalog.json"), data, 0600)
	pack := EnvironmentPackage{ID: hash(data), Platform: bundle.Platform, ZMKRevision: bundle.ZMKRevision, Boards: bundle.Boards, ToolchainID: bundle.ToolchainID, Source: nativeenv.Source{URL: "https://example.invalid/prepared/catalog.json", SHA256: hash(data)}}
	s.Packages = []EnvironmentPackage{pack}
	return s, p, d.Descriptor(), dir
}

func TestPreparedInstallOfflineReuseVerificationRepairRemovalAndPreferences(t *testing.T) {
	s, p, plugin, dir := fixture(t)
	if state := s.State(p, plugin); state.Provider != "docker" {
		t.Fatal("not Docker by default", state)
	}
	if err := s.Select("native", p, plugin); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Provider(p, plugin); err == nil {
		t.Fatal("unpublished package tried a network install")
	}
	if err := s.Run(context.Background(), "install", dir, p, plugin); err != nil {
		t.Fatal(err)
	}
	if err := s.Run(context.Background(), "verify", "", p, plugin); err != nil {
		t.Fatal(err)
	}
	if _, _, ready, err := s.Provider(p, plugin); err != nil || !ready {
		t.Fatal(ready, err)
	}
	restored, err := New(s.Root)
	if err != nil {
		t.Fatal(err)
	}
	restored.Packages = s.Packages
	if got := restored.State(p, plugin); got.Provider != "native" || got.EnvironmentID != s.Packages[0].ID {
		t.Fatal(got)
	}
	profile := s.State(p, plugin).Store.Components[0]
	file := filepath.Join(s.Environment.Root, "c", profile.ID, profile.Kind, "fixture")
	if err := os.WriteFile(file, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Run(context.Background(), "verify", "", p, plugin); err == nil {
		t.Fatal("corruption missed")
	}
	if err := s.Run(context.Background(), "repair", "", p, plugin); err != nil {
		t.Fatal(err)
	}
	if err := s.Run(context.Background(), "clear-cache", "", p, plugin); err != nil {
		t.Fatal(err)
	}
	if len(s.State(p, plugin).Store.Components) != 3 {
		t.Fatal("cache cleanup removed tools")
	}
	// An absent prepared directory must not prevent installed offline builds.
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	if _, _, ready, err := restored.Provider(p, plugin); err != nil || !ready {
		t.Fatal(ready, err)
	}
	if err := s.Run(context.Background(), "remove", "", p, plugin); err != nil {
		t.Fatal(err)
	}
	if len(s.State(p, plugin).Store.Components) != 0 {
		t.Fatal("unused tools retained")
	}
	// Publishing the same pin enables HTTPS repair/reinstall even if the old
	// offline test folder association is no longer available.
	s.Packages[0].Published = true
	s.Environment.Client = LocalClient(dir+"-moved", s.Packages[0].Source.URL)
	if err := s.Run(context.Background(), "install", "", p, plugin); err != nil {
		t.Fatal("published source was shadowed by a stale prepared folder", err)
	}
	if err := s.Select("docker", p, plugin); err != nil {
		t.Fatal(err)
	}
	provider, pack, _, err := s.Provider(p, plugin)
	if err != nil || pack != nil || provider == nil {
		t.Fatal("Docker fallback choice failed", err)
	}
}

func TestUnsupportedEnvironmentAndCancelledPreparationPreservePreferences(t *testing.T) {
	s, p, plugin, dir := fixture(t)
	changed := plugin
	changed.Modules = []models.Module{{Name: "unsupported", URL: "https://example.invalid/module", Revision: "v1"}}
	if err := s.Select("native", p, changed); err == nil {
		t.Fatal("unsupported revision accepted")
	}
	s.Begin("install")
	if err := s.Run(context.Background(), "install", dir, p, changed); err == nil || s.State(p, plugin).Operation.Status == "running" {
		t.Fatal("unsupported request left a running operation", err)
	}
	if s.State(p, plugin).Provider != "docker" {
		t.Fatal("failed selection changed preference")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Run(ctx, "install", dir, p, plugin); err == nil {
		t.Fatal("cancel ignored")
	}
	if state := s.State(p, plugin); state.Operation.Status != "cancelled" || len(state.Store.Profiles) != 0 {
		t.Fatal(state)
	}
	if err := s.Run(context.Background(), "install", dir, p, plugin); err != nil {
		t.Fatal("cancel prevented retry", err)
	}
	if err := s.Select("magic", p, plugin); err == nil {
		t.Fatal("unknown provider accepted")
	}
}

func TestLocalTransportRangeAndContainment(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "part"), []byte("0123456789"), 0600)
	client := LocalClient(dir, "https://example.invalid/assets/catalog.json")
	req, _ := http.NewRequest("GET", "https://example.invalid/assets/part", nil)
	req.Header.Set("Range", "bytes=4-")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 206 || string(body) != "456789" || res.Header.Get("Content-Range") != "bytes 4-9/10" {
		t.Fatal(res, string(body))
	}
	for _, url := range []string{"https://other.invalid/assets/part", "https://example.invalid/assets/../part", "https://example.invalid/assets/sub/part"} {
		if res, err := client.Get(url); err == nil {
			res.Body.Close()
			t.Fatal("escaped local transport", url)
		}
	}
}
