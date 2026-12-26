package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"z-mapflow/internal/compilation"
	"z-mapflow/internal/devices"
	"z-mapflow/internal/devices/soflev2"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/project"
	"z-mapflow/internal/settingsbundle"
)

func settingsFixture(t *testing.T) (*App, models.Project, settingsbundle.Bundle) {
	t.Helper()
	r, err := devices.NewRegistry(soflev2.NewDevice())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ps := &project.Service{Root: root, Registry: r}
	p, err := ps.New("sofle_v2")
	if err != nil {
		t.Fatal(err)
	}
	p, err = ps.Save(p)
	if err != nil {
		t.Fatal(err)
	}
	compiler, err := compilation.New(root)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{registry: r, projects: ps, compiler: compiler}
	// Clone so an imported recipe cannot mutate the source fixture.
	imported, err := ps.New("sofle_v2")
	if err != nil {
		t.Fatal(err)
	}
	imported.VariantID = "nice_nano_v2_dongle"
	imported.ExtraConfig = "CONFIG_ZMK_USB_LOGGING=y"
	imported.Layout.Layers[0].Keys[0].Code = "&kp Z"
	imported.Layout.Layers[0].Name = "Notebook"
	b, err := settingsbundle.New(imported, settingsbundle.Preferences{Locale: "pt-BR", Compiler: compilation.PortablePreferences{Provider: "native", Platform: nativeenv.HostPlatform()}}, r)
	if err != nil {
		t.Fatal(err)
	}
	return a, p, b
}

func TestImportCompleteSettingsAndRecovery(t *testing.T) {
	a, p, b := settingsFixture(t)
	p.Layout.Layers[0].Name = "Unsaved desktop edits"
	result, err := a.restoreSettings(b, p, "en")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Applied || !result.ImportedProject || result.Locale != "pt-BR" || len(result.Warnings) != 0 {
		t.Fatal(result)
	}
	session, err := a.projects.Load()
	if err != nil {
		t.Fatal(err)
	}
	before, err := firmware.Generate(b.Project, a.registry)
	if err != nil {
		t.Fatal(err)
	}
	after, err := firmware.Generate(session.Project, a.registry)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("different sources after import", err)
	}
	reopened, err := compilation.New(a.projects.Root)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.ExportPreferences().Provider != "native" {
		t.Fatal("native preference not persisted")
	}
	previous, err := settingsbundle.Read(result.RecoveryPath, a.registry)
	if err != nil {
		t.Fatal(err)
	}
	if previous.Project.Layout.Layers[0].Name != "Unsaved desktop edits" || previous.Preferences.Locale != "en" {
		t.Fatal("recovery lost unsaved edits/preferences")
	}
	restored, err := a.restoreSettings(previous, session.Project, "pt-BR")
	if err != nil {
		t.Fatal(err)
	}
	if restored.Session.Project.Layout.Layers[0].Name != "Unsaved desktop edits" || a.compiler.ExportPreferences().Provider != "docker" {
		t.Fatal("cannot restore previous settings")
	}
}

func TestImportSkipsIncompatiblePluginButAppliesPreferences(t *testing.T) {
	for _, scenario := range []string{"missing plugin", "plugin version", "variant", "recipe changed", "invalid reference"} {
		t.Run(scenario, func(t *testing.T) {
			a, p, b := settingsFixture(t)
			original, err := os.ReadFile(filepath.Join(a.projects.Root, "project.json"))
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "missing plugin":
				b.Project.PluginID = "missing"
			case "plugin version":
				b.Project.PluginVersion = "incompatible"
			case "variant":
				b.Project.VariantID = "missing"
			case "recipe changed":
				b.Project.ExtraConfig += "\nCONFIG_ZMK_BLE_PASSKEY_ENTRY=y"
			case "invalid reference":
				b.Project.Layout.Layers[0].Keys[0].Code = "&missing"
			}
			result, err := a.restoreSettings(b, p, "en")
			if err != nil {
				t.Fatal(err)
			}
			if !result.Applied || result.ImportedProject || result.Locale != "pt-BR" || len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "skipped") {
				t.Fatal(result)
			}
			unchanged, err := os.ReadFile(filepath.Join(a.projects.Root, "project.json"))
			if err != nil {
				t.Fatal(err)
			}
			if string(unchanged) != string(original) {
				t.Fatal("incompatible import changed the local keyboard")
			}
			if a.compiler.ExportPreferences().Provider != "native" {
				t.Fatal("compatible compiler preference not imported")
			}
		})
	}
}

func TestImportSkipsInvalidIndependentPreferences(t *testing.T) {
	a, p, b := settingsFixture(t)
	b.Preferences.Locale = "unsupported"
	b.Preferences.Compiler.Provider = "unknown"
	result, err := a.restoreSettings(b, p, "en")
	if err != nil {
		t.Fatal(err)
	}
	if !result.ImportedProject || len(result.Warnings) != 2 || result.Locale != "en" || a.compiler.ExportPreferences().Provider != "docker" {
		t.Fatal(result)
	}
}

func TestFailedPreferenceWriteRollsBackProject(t *testing.T) {
	a, p, b := settingsFixture(t)
	original, err := os.ReadFile(filepath.Join(a.projects.Root, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(a.projects.Root, "compilation.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = a.restoreSettings(b, p, "en"); err == nil {
		t.Fatal("write unexpectedly succeeded")
	}
	unchanged, err := os.ReadFile(filepath.Join(a.projects.Root, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(unchanged) != string(original) || a.compiler.ExportPreferences().Provider != "docker" {
		t.Fatal("partial import persisted")
	}
	if _, err = settingsbundle.Read(filepath.Join(a.projects.Root, "settings", "previous-settings.zip"), a.registry); err != nil {
		t.Fatal("recovery unavailable", err)
	}
}

func TestImportNothingCompatibleDoesNotWrite(t *testing.T) {
	a, p, b := settingsFixture(t)
	b.Project.PluginID = "missing"
	b.Preferences.Locale = "unsupported"
	b.Preferences.Compiler.Provider = "unknown"
	if _, err := a.restoreSettings(b, p, "en"); err == nil {
		t.Fatal("nothing compatible accepted")
	}
	if _, err := os.Stat(filepath.Join(a.projects.Root, "settings")); !os.IsNotExist(err) {
		t.Fatal("empty import wrote files", err)
	}
}

func TestLegacyKeymapImportPreservesSavedComboNames(t *testing.T) {
	a, p, _ := settingsFixture(t)
	p.Layout.Combos = []models.Combo{
		{ID: "zm_import_20", Name: "dongle_bootloader", Positions: []int{0, 1}, Binding: "&bootloader", TimeoutMs: 50, LayerIDs: []string{}},
		{ID: "zm_867e0d259301405a9749e784c875d284", Name: "combo_studio_unlock", Positions: []int{2, 3}, Binding: "&kp F1", TimeoutMs: 75, LayerIDs: []string{}},
	}
	saved, err := a.projects.Save(p)
	if err != nil {
		t.Fatal(err)
	}
	files, err := firmware.Generate(saved, a.registry)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "sofle.keymap")
	source := strings.Replace(files[0].Content, "timeout-ms = <50>", "timeout-ms = <220>", 1)
	if err = os.WriteFile(dest, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	imported, err := a.importProjectFile(dest, p.PluginID, p.VariantID)
	if err != nil {
		t.Fatal(err)
	}
	for i, original := range p.Layout.Combos {
		if imported.Project.Layout.Combos[i].Name != original.Name {
			t.Fatal("local name was lost")
		}
	}
	if imported.Project.Layout.Combos[0].TimeoutMs != 220 {
		t.Fatal("local settings overwrote edited keymap")
	}
	unchanged, err := a.projects.Load()
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Project.Revision != saved.Revision {
		t.Fatal("import changed saved project without saving")
	}
}

func TestUnifiedImportDetectsKeymapAndKeepsApplicationPreferences(t *testing.T) {
	a, p, b := settingsFixture(t)
	files, err := firmware.Generate(b.Project, a.registry)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "edited.KEYMAP")
	if err = os.WriteFile(path, []byte(files[0].Content), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(a.projects.Root, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.importSettingsFromFile(path, p, "en")
	if err != nil {
		t.Fatal(err)
	}
	if result.Kind != "keymap" || !result.Applied || !result.ImportedProject || result.Session.HasSaved || result.Locale != "en" || result.RecoveryPath != "" {
		t.Fatal(result)
	}
	if a.compiler.ExportPreferences().Provider != "docker" {
		t.Fatal("keymap changed compiler preference")
	}
	after, err := os.ReadFile(filepath.Join(a.projects.Root, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("keymap import saved before confirmation")
	}
}

func TestUnifiedImportRejectsUnrelatedZIPAndUnsupportedFilesWithoutChanges(t *testing.T) {
	for _, name := range []string{"settings.zip", "project.json", "notes.txt"} {
		t.Run(name, func(t *testing.T) {
			a, p, _ := settingsFixture(t)
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, []byte(`{"unrelated":true}`), 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filepath.Join(a.projects.Root, "project.json"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = a.importSettingsFromFile(path, p, "en"); err == nil {
				t.Fatal("unrelated file accepted")
			}
			after, err := os.ReadFile(filepath.Join(a.projects.Root, "project.json"))
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) || a.compiler.ExportPreferences().Provider != "docker" {
				t.Fatal("failed import changed settings")
			}
		})
	}
}
