package settingsbundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"z-mapflow/internal/compilation"
	"z-mapflow/internal/devices"
	"z-mapflow/internal/devices/soflev2"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/project"
)

func fixture(t *testing.T) (Bundle, *devices.Registry) {
	t.Helper()
	r, err := devices.NewRegistry(soflev2.NewDevice())
	if err != nil {
		t.Fatal(err)
	}
	p, err := (&project.Service{Registry: r}).New("sofle_v2")
	if err != nil {
		t.Fatal(err)
	}
	p.VariantID = "nice_nano_v2_dongle"
	p.ExtraConfig = "CONFIG_ZMK_USB_LOGGING=y"
	p.Headers = map[string]string{"custom.h": "#define CUSTOM_A A\n"}
	p.BuildTargets = []models.BuildTarget{{TargetID: "dongle", Snippets: []string{"studio-rpc-usb-uart"}}}
	b, err := New(p, Preferences{Locale: "pt-BR", Compiler: compilation.PortablePreferences{Provider: "native", Platform: nativeenv.HostPlatform()}}, r)
	if err != nil {
		t.Fatal(err)
	}
	return b, r
}

func TestCompleteRecipeRoundTripWithoutArtifacts(t *testing.T) {
	b, r := fixture(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.zip")
	if err := os.WriteFile(filepath.Join(dir, "do-not-export.uf2"), []byte("firmware"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, b); err != nil {
		t.Fatal(err)
	}
	restored, err := Read(path, r)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored, b) {
		t.Fatal("recipe/preferences changed")
	}
	before, err := firmware.Generate(b.Project, r)
	if err != nil {
		t.Fatal(err)
	}
	after, err := firmware.Generate(restored.Project, r)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("generated firmware sources changed", err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 3 {
		t.Fatal("unexpected files exported")
	}
	for _, f := range z.File {
		if f.Name != "manifest.json" && f.Name != "project.json" && f.Name != "preferences.json" {
			t.Fatal(f.Name)
		}
	}
}

func TestIncompatibleProjectCanBeReadForPartialImport(t *testing.T) {
	b, r := fixture(t)
	b.Project.PluginID = "not-installed"
	path := filepath.Join(t.TempDir(), "settings.zip")
	if err := Write(path, b); err != nil {
		t.Fatal(err)
	}
	decoded, err := Read(path, r)
	if err != nil {
		t.Fatal("cannot import independent application preferences", err)
	}
	if decoded.CheckProject(r) == nil {
		t.Fatal("missing plugin accepted")
	}
	if decoded.Preferences.Locale != "pt-BR" {
		t.Fatal("lost compatible preferences")
	}
}

func TestRecipeChangeDetected(t *testing.T) {
	b, r := fixture(t)
	b.Project.Layout.Layers[0].Keys[0].Code = "&kp Z"
	// Encoder clicks must remain consistent, so modify a regular key.
	if err := b.CheckProject(r); err == nil {
		t.Fatal("modified recipe accepted")
	}
}

func TestRejectInvalidZIPContents(t *testing.T) {
	b, r := fixture(t)
	encode := func(v any) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, scenario := range []string{"traversal", "duplicate", "symlink", "oversized", "corrupt", "schema"} {
		t.Run(scenario, func(t *testing.T) {
			var buf bytes.Buffer
			w := zip.NewWriter(&buf)
			manifest := b.Manifest
			if scenario == "schema" {
				manifest.Schema = 900
			}
			names := []string{"manifest.json", "project.json", "preferences.json"}
			data := [][]byte{encode(manifest), encode(b.Project), encode(b.Preferences)}
			switch scenario {
			case "traversal":
				names[2] = "../preferences.json"
			case "duplicate":
				names[2] = "project.json"
			case "oversized":
				data[2] = bytes.Repeat([]byte(" "), maxEntryBytes+1)
			case "corrupt":
				data[2] = []byte("{")
			}
			for i, name := range names {
				h := &zip.FileHeader{Name: name, Method: zip.Deflate}
				if scenario == "symlink" && i == 2 {
					h.SetMode(os.ModeSymlink | 0600)
				}
				f, err := w.CreateHeader(h)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.Write(data[i]); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := Decode(buf.Bytes(), r); err == nil {
				t.Fatal("invalid archive accepted")
			}
		})
	}
}
