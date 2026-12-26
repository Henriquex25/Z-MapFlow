// Package settingsbundle transfers the editable recipe, never build artifacts.
package settingsbundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"time"
	"z-mapflow/internal/compilation"
	"z-mapflow/internal/devices"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/models"
	"z-mapflow/internal/project"
	"z-mapflow/internal/storage"
	"z-mapflow/internal/version"
)

const MaxArchiveBytes = 8 << 20
const maxEntryBytes = 4 << 20

type Manifest struct {
	Format       string `json:"format"`
	Schema       int    `json:"schema"`
	AppVersion   string `json:"appVersion"`
	CreatedAt    string `json:"createdAt"`
	RecipeSHA256 string `json:"recipeSha256"`
}

type Preferences struct {
	Locale   string                          `json:"locale"`
	Compiler compilation.PortablePreferences `json:"compiler"`
}

type Bundle struct {
	Manifest    Manifest       `json:"manifest"`
	Project     models.Project `json:"project"`
	Preferences Preferences    `json:"preferences"`
}

func digest(p models.Project, r *devices.Registry) (string, error) {
	files, err := firmware.Generate(p, r)
	if err != nil {
		return "", err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	d, err := r.Get(p.PluginID)
	if err != nil {
		return "", err
	}
	profile := firmware.BuildProfile(p, d.Descriptor())
	p.Revision = ""
	p.SavedAt = ""
	data, err := json.Marshal(struct {
		Project                 models.Project
		Sources                 []firmware.SourceFile
		ZMKRevision, BuildImage string
	}{p, files, profile.ZMKRevision, profile.BuildImage})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func New(p models.Project, prefs Preferences, r *devices.Registry) (Bundle, error) {
	p = project.Migrate(p)
	b := Bundle{Project: p, Preferences: prefs, Manifest: Manifest{Format: "z-mapflow-settings", Schema: 1, AppVersion: version.Version, CreatedAt: time.Now().UTC().Format(time.RFC3339)}}
	if err := project.Validate(p, r); err != nil {
		return Bundle{}, err
	}
	hash, err := digest(p, r)
	if err != nil {
		return Bundle{}, err
	}
	b.Manifest.RecipeSHA256 = hash
	return b, b.Validate(r)
}

func (b Bundle) Validate(r *devices.Registry) error {
	if err := b.ValidateEnvelope(); err != nil {
		return err
	}
	if b.Preferences.Locale != "en" && b.Preferences.Locale != "pt-BR" {
		return fmt.Errorf("Invalid interface language in settings archive")
	}
	if err := b.Preferences.Compiler.Validate(); err != nil {
		return err
	}
	return b.CheckProject(r)
}

func (b Bundle) ValidateEnvelope() error {
	if b.Manifest.Format != "z-mapflow-settings" || b.Manifest.Schema != 1 {
		return fmt.Errorf("Unsupported settings archive format")
	}
	return nil
}

// CheckProject validates the whole dependent keyboard recipe. Callers may skip
// this project and still import independent application preferences.
func (b Bundle) CheckProject(r *devices.Registry) error {
	if err := project.Validate(b.Project, r); err != nil {
		return err
	}
	hash, err := digest(b.Project, r)
	if err != nil {
		return err
	}
	if hash != b.Manifest.RecipeSHA256 {
		return fmt.Errorf("Settings recipe differs from the exported recipe. Use the same compatible application version as the source computer (%s).", b.Manifest.AppVersion)
	}
	return nil
}

func Write(path string, b Bundle) error {
	var output bytes.Buffer
	w := zip.NewWriter(&output)
	entries := []struct {
		name  string
		value any
	}{{"manifest.json", b.Manifest}, {"project.json", b.Project}, {"preferences.json", b.Preferences}}
	for _, entry := range entries {
		data, err := json.MarshalIndent(entry.value, "", "  ")
		if err != nil {
			return err
		}
		if len(data) > maxEntryBytes {
			return fmt.Errorf("Settings archive exceeds size limit")
		}
		f, err := w.Create(entry.name)
		if err != nil {
			return err
		}
		if _, err = f.Write(data); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	if output.Len() > MaxArchiveBytes {
		return fmt.Errorf("Settings archive exceeds size limit")
	}
	return storage.AtomicWrite(path, output.Bytes())
}

func Read(path string, r *devices.Registry) (Bundle, error) {
	f, err := os.Open(path)
	if err != nil {
		return Bundle{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxArchiveBytes+1))
	if err != nil {
		return Bundle{}, err
	}
	if len(data) > MaxArchiveBytes {
		return Bundle{}, fmt.Errorf("Settings archive exceeds size limit")
	}
	return Decode(data, r)
}

func Decode(data []byte, r *devices.Registry) (Bundle, error) {
	if len(data) > MaxArchiveBytes {
		return Bundle{}, fmt.Errorf("Settings archive exceeds size limit")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Bundle{}, fmt.Errorf("Invalid settings ZIP: %w", err)
	}
	var b Bundle
	expected := map[string]any{"manifest.json": &b.Manifest, "project.json": &b.Project, "preferences.json": &b.Preferences}
	if len(z.File) != len(expected) {
		return b, fmt.Errorf("Invalid settings archive contents")
	}
	total := 0
	for _, f := range z.File {
		target, ok := expected[f.Name]
		if !ok || !f.Mode().IsRegular() || f.UncompressedSize64 > maxEntryBytes {
			return Bundle{}, fmt.Errorf("Invalid settings archive entry: %s", f.Name)
		}
		delete(expected, f.Name)
		entry, err := f.Open()
		if err != nil {
			return Bundle{}, err
		}
		content, readErr := io.ReadAll(io.LimitReader(entry, maxEntryBytes+1))
		closeErr := entry.Close()
		if readErr != nil {
			return Bundle{}, readErr
		}
		if closeErr != nil {
			return Bundle{}, closeErr
		}
		total += len(content)
		if len(content) > maxEntryBytes || total > MaxArchiveBytes {
			return Bundle{}, fmt.Errorf("Settings archive exceeds size limit")
		}
		if err = json.Unmarshal(content, target); err != nil {
			return Bundle{}, fmt.Errorf("Invalid settings archive JSON: %w", err)
		}
	}
	if err = b.ValidateEnvelope(); err != nil {
		return Bundle{}, err
	}
	return b, nil
}
