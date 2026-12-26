package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	hostruntime "runtime"
	"strings"
	"z-mapflow/internal/models"
	"z-mapflow/internal/settingsbundle"
	"z-mapflow/internal/storage"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type SettingsImportResult struct {
	Kind            string         `json:"kind"`
	Session         models.Session `json:"session"`
	Locale          string         `json:"locale"`
	Warnings        []string       `json:"warnings"`
	Applied         bool           `json:"applied"`
	ImportedProject bool           `json:"importedProject"`
	RecoveryPath    string         `json:"recoveryPath"`
}

func (a *App) settingsIdle() error {
	if err := a.ready(); err != nil {
		return err
	}
	if a.compiler == nil {
		return fmt.Errorf("Compiler settings unavailable")
	}
	if a.builds != nil {
		if b := a.builds.Current(); b != nil && b.Status == "running" {
			return fmt.Errorf("Wait for or cancel the current build.")
		}
	}
	return nil
}

func (a *App) settingsBundle(p models.Project, locale string) (settingsbundle.Bundle, error) {
	return settingsbundle.New(p, settingsbundle.Preferences{Locale: locale, Compiler: a.compiler.ExportPreferences()}, a.registry)
}

func (a *App) ExportSettings(p models.Project, locale string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.settingsIdle(); err != nil {
		return "", err
	}
	if !a.operation.TryLock() {
		return "", fmt.Errorf("Wait for the active firmware or environment operation.")
	}
	defer a.operation.Unlock()
	b, err := a.settingsBundle(p, locale)
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: a.tr("Export settings"), DefaultFilename: "z-mapflow-settings.zip", Filters: []runtime.FileFilter{{DisplayName: a.tr("Complete settings (.zip)"), Pattern: "*.zip"}}})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		path += ".zip"
	}
	return path, settingsbundle.Write(path, b)
}

func (a *App) ImportSettings(current models.Project, locale string) (SettingsImportResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.settingsIdle(); err != nil {
		return SettingsImportResult{}, err
	}
	if !a.operation.TryLock() {
		return SettingsImportResult{}, fmt.Errorf("Wait for the active firmware or environment operation.")
	}
	defer a.operation.Unlock()
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: a.tr("Import"), Filters: []runtime.FileFilter{{DisplayName: a.tr("Keymap or complete settings"), Pattern: "*.keymap;*.zip"}, {DisplayName: a.tr("ZMK keymap (.keymap)"), Pattern: "*.keymap"}, {DisplayName: a.tr("Complete settings (.zip)"), Pattern: "*.zip"}}})
	if err != nil || path == "" {
		return SettingsImportResult{}, err
	}
	return a.importSettingsFromFile(path, current, locale)
}

func (a *App) importSettingsFromFile(path string, current models.Project, locale string) (SettingsImportResult, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".keymap":
		session, err := a.importProjectFile(path, current.PluginID, current.VariantID)
		if err != nil {
			return SettingsImportResult{}, err
		}
		return SettingsImportResult{Kind: "keymap", Applied: true, ImportedProject: true, Session: session, Locale: locale, Warnings: []string{}}, nil
	case ".zip":
		// The archive reader validates its actual contents before any changes.
	default:
		return SettingsImportResult{}, fmt.Errorf("Unsupported import file. Select a .keymap or Z-MapFlow settings .zip.")
	}
	b, err := settingsbundle.Read(path, a.registry)
	if err != nil {
		return SettingsImportResult{}, err
	}
	d, _ := a.registry.Get(b.Project.PluginID)
	keyboard := b.Project.PluginID
	if d != nil {
		keyboard = d.Descriptor().Name
	}
	plan := a.planSettings(b)
	if !plan.project && !plan.locale && !plan.compiler {
		return SettingsImportResult{}, fmt.Errorf("No compatible settings to import")
	}
	yes, no := a.tr("Import settings"), a.tr("Cancel")
	if hostruntime.GOOS == "linux" || hostruntime.GOOS == "windows" {
		yes, no = "Yes", "No"
	}
	warning := ""
	if len(plan.warnings) > 0 {
		warning = "\n\n" + strings.Join(plan.warnings, "\n")
	}
	answer, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: a.tr("Replace settings on this computer?"), Message: a.tr("Keyboard: {0}\nHardware: {1}\nExported: {2}\nApplication: {3}\nCompiler: {4}\n\nCompatible settings will replace the current settings, including unsaved changes. Complete settings are applied and saved immediately after confirmation. Items listed as skipped will be kept on this computer. A recovery copy will be saved before importing. No firmware will be compiled or flashed.", keyboard, b.Project.VariantID, b.Manifest.CreatedAt, b.Manifest.AppVersion, b.Preferences.Compiler.Provider) + warning, Buttons: []string{yes, no}, DefaultButton: no, CancelButton: no})
	if err != nil || answer != yes {
		return SettingsImportResult{}, err
	}
	return a.restoreSettings(b, current, locale)
}

type settingsPlan struct {
	project, locale, compiler bool
	warnings                  []string
}

func (a *App) planSettings(b settingsbundle.Bundle) settingsPlan {
	plan := settingsPlan{project: true, locale: true, compiler: true, warnings: []string{}}
	if err := b.CheckProject(a.registry); err != nil {
		plan.project = false
		plan.warnings = append(plan.warnings, a.tr("Keyboard project skipped: {0}", err.Error()))
	}
	if b.Preferences.Locale != "en" && b.Preferences.Locale != "pt-BR" {
		plan.locale = false
		plan.warnings = append(plan.warnings, a.tr("Interface language skipped: unsupported language."))
	}
	if err := b.Preferences.Compiler.Validate(); err != nil {
		plan.compiler = false
		plan.warnings = append(plan.warnings, a.tr("Compiler preference skipped: {0}", err.Error()))
	}
	return plan
}

// restoreSettings is called under the project and firmware-operation locks.
// Dependent keyboard resources are imported together, or all kept unchanged.
func (a *App) restoreSettings(b settingsbundle.Bundle, current models.Project, locale string) (SettingsImportResult, error) {
	if err := b.ValidateEnvelope(); err != nil {
		return SettingsImportResult{}, err
	}
	plan := a.planSettings(b)
	if !plan.project && !plan.locale && !plan.compiler {
		return SettingsImportResult{}, fmt.Errorf("No compatible settings to import")
	}
	previous, err := a.settingsBundle(current, locale)
	if err != nil {
		return SettingsImportResult{}, err
	}
	recovery := filepath.Join(a.projects.Root, "settings", "previous-settings.zip")
	if err = settingsbundle.Write(recovery, previous); err != nil {
		return SettingsImportResult{}, err
	}
	result := SettingsImportResult{Kind: "complete", Applied: true, ImportedProject: plan.project, Locale: locale, RecoveryPath: recovery, Warnings: plan.warnings}
	if plan.locale {
		result.Locale = b.Preferences.Locale
	}
	projectPath := filepath.Join(a.projects.Root, "project.json")
	var oldProject []byte
	existed := false
	target := current
	if plan.project {
		oldProject, err = os.ReadFile(projectPath)
		existed = err == nil
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return SettingsImportResult{}, err
		}
		target, err = a.projects.Save(b.Project)
		if err != nil {
			return SettingsImportResult{}, err
		}
		d, _ := a.registry.Get(target.PluginID)
		result.Session = models.Session{Project: target, Plugin: d.Descriptor(), HasSaved: true}
	}
	if plan.compiler {
		d, err := a.registry.Get(target.PluginID)
		if err != nil {
			return SettingsImportResult{}, err
		}
		prefs := b.Preferences.Compiler
		if !plan.project {
			prefs.EnvironmentID = ""
		}
		if err = a.compiler.ImportPreferences(prefs, target, d.Descriptor()); err != nil {
			if plan.project {
				var rollback error
				if existed {
					rollback = storage.AtomicWrite(projectPath, oldProject)
				} else {
					rollback = os.Remove(projectPath)
				}
				if rollback != nil {
					return SettingsImportResult{}, fmt.Errorf("%w; project rollback failed: %v; recovery: %s", err, rollback, recovery)
				}
			}
			return SettingsImportResult{}, err
		}
	}
	return result, nil
}
