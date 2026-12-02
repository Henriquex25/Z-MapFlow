package firmware

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/storage"
)

type environmentProvider struct {
	missingProvenance bool
	started, release  chan struct{}
}

func (environmentProvider) BuildEnvironment(plugin models.Plugin) Environment {
	return Environment{Provider: "native", CatalogID: strings.Repeat("a", 64), ZMKRevision: plugin.ZMKRevision, ToolchainID: strings.Repeat("b", 64)}
}
func (p environmentProvider) Run(ctx context.Context, dir string, project models.Project, plugin models.Plugin, log func(string)) error {
	return p.RunProgress(ctx, dir, project, plugin, log, func(nativeenv.Progress) {})
}
func (p environmentProvider) RunProgress(ctx context.Context, dir string, project models.Project, plugin models.Plugin, log func(string), report func(nativeenv.Progress)) error {
	report(nativeenv.Progress{Stage: "download", Component: "runtime", Bytes: 5, Total: 10})
	if p.started != nil {
		close(p.started)
		<-p.release
	}
	if !p.missingProvenance {
		if err := storage.AtomicJSON(filepath.Join(dir, "native-environment.json"), nativeenv.Installed{ID: strings.Repeat("a", 64), Bundle: nativeenv.Bundle{ZMKRevision: plugin.ZMKRevision, ToolchainID: strings.Repeat("b", 64)}, Digests: map[string]string{"runtime": "verified"}}); err != nil {
			return err
		}
	}
	return (fakeProvider{}).Run(ctx, dir, project, plugin, log)
}

func TestEnvironmentSnapshotProgressAndLegacyDockerFingerprints(t *testing.T) {
	r, p := fixture(t)
	m := Manager{Root: t.TempDir(), Registry: r}
	provider := environmentProvider{started: make(chan struct{}), release: make(chan struct{})}
	b, err := m.StartWithProvider(context.Background(), p, provider)
	if err != nil {
		t.Fatal(err)
	}
	<-provider.started
	current := m.Current()
	if current.Preparation == nil || current.Preparation.Bytes != 5 {
		t.Fatal(current)
	}
	current.Environment.CatalogID = "mutated"
	current.Preparation.Bytes = 9
	if m.Current().Environment.CatalogID == "mutated" || m.Current().Preparation.Bytes != 5 {
		t.Fatal("snapshot aliases mutable state")
	}
	close(provider.release)
	m.Close()
	result, err := m.Result(b.ID)
	if err != nil || result.Status != "success" || result.Environment.Components["runtime"] != "verified" {
		t.Fatal(result, err)
	}
	legacy, err := m.StartWithProvider(context.Background(), p, fakeProvider{})
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	files, _ := Generate(p, r)
	d, _ := r.Get(p.PluginID)
	want := Fingerprints(p, BuildProfile(p, d.Descriptor()), files)
	for target, value := range legacy.Fingerprints {
		if value != want[target] || value == result.Fingerprints[target] {
			t.Fatal("environment change did not invalidate advice", target)
		}
	}
}

func TestNativeMissingProvenanceCannotProduceFlashableBuild(t *testing.T) {
	r, p := fixture(t)
	m := Manager{Root: t.TempDir(), Registry: r}
	_, err := m.StartWithProvider(context.Background(), p, environmentProvider{missingProvenance: true})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for m.Current().Status == "running" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if result := m.Current(); result.Status != "failed" || len(result.Artifacts) != 0 {
		t.Fatal(result)
	}
}

func TestNativeKeyOnlyAdviceAndToolchainChanges(t *testing.T) {
	r, p := fixture(t)
	p.VariantID = "nice_nano_v2_dongle"
	d, _ := r.Get(p.PluginID)
	get := func(p models.Project, id string) map[string]string {
		files, err := Generate(p, r)
		if err != nil {
			t.Fatal(err)
		}
		return environmentFingerprints(Fingerprints(p, BuildProfile(p, d.Descriptor()), files), Environment{Provider: "native", CatalogID: id})
	}
	before := get(p, "catalog-one")
	p.Layout.Layers[0].Keys[4].Code = "&kp X"
	after := get(p, "catalog-one")
	if before["left"] != after["left"] || before["right"] != after["right"] || before["dongle"] == after["dongle"] {
		t.Fatal("key-only update advice changed")
	}
	updated := get(p, "catalog-two")
	for _, target := range []string{"left", "right", "dongle"} {
		if after[target] == updated[target] {
			t.Fatal("environment switch missed", target)
		}
	}
}

func TestNativeRejectsStudioBeforeDownloadingUnpreparedProtocolTools(t *testing.T) {
	r, p := fixture(t)
	d, _ := r.Get(p.PluginID)
	plugin := d.Descriptor()
	for _, config := range []string{"CONFIG_ZMK_STUDIO=y", "CONFIG_ZMK_STUDIO_RPC=y", "CONFIG_NANOPB=y"} {
		p.ExtraConfig = config
		if _, err := NativeRequirement(p, BuildProfile(p, plugin)); err == nil || !strings.Contains(err.Error(), "Use Docker") {
			t.Fatal(config, err)
		}
	}
	p.ExtraConfig = "# CONFIG_ZMK_STUDIO=y\nCONFIG_ZMK_STUDIO=n"
	if _, err := NativeRequirement(p, BuildProfile(p, plugin)); err != nil {
		t.Fatal("disabled/commented Studio blocked native compilation", err)
	}
	p.BuildTargets = []models.BuildTarget{{TargetID: "left", CMakeArgs: []string{"-DCONFIG_ZMK_STUDIO:BOOL=ON"}}}
	if _, err := NativeRequirement(p, BuildProfile(p, plugin)); err == nil {
		t.Fatal("target Studio enabled an unsupported protocol generator")
	}
}
