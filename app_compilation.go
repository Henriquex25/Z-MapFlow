package main

import (
	"context"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	hostruntime "runtime"
	"time"
	"z-mapflow/internal/compilation"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/models"
)

func (a *App) compilerPlugin(p models.Project) (models.Plugin, error) {
	if err := a.ready(); err != nil {
		return models.Plugin{}, err
	}
	if a.compiler == nil {
		return models.Plugin{}, fmt.Errorf("Compiler settings unavailable")
	}
	d, err := a.registry.Get(p.PluginID)
	if err != nil {
		return models.Plugin{}, fmt.Errorf("Unknown keyboard plugin")
	}
	return d.Descriptor(), nil
}

func (a *App) GetCompilationStatus(p models.Project) (compilation.State, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	plugin, err := a.compilerPlugin(p)
	if err != nil {
		return compilation.State{}, err
	}
	state := a.compiler.State(p, plugin)
	if b := a.builds.Current(); b != nil {
		state.Busy = b.Status == "running"
		token := b.ID + ":" + b.Status
		if !state.Busy && state.Operation.Status != "running" && a.compilerInspection != token {
			if err := a.compiler.Refresh(); err == nil {
				a.compilerInspection = token
				state = a.compiler.State(p, plugin)
			}
		}
	}
	state.Busy = state.Busy || state.Operation.Status == "running"
	return state, nil
}

func (a *App) SetCompilationProvider(provider string, p models.Project) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	plugin, err := a.compilerPlugin(p)
	if err != nil {
		return err
	}
	if !a.operation.TryLock() {
		return fmt.Errorf("Wait for the active firmware or environment operation.")
	}
	defer a.operation.Unlock()
	if b := a.builds.Current(); b != nil && b.Status == "running" {
		return fmt.Errorf("Wait for or cancel the current build.")
	}
	return a.compiler.Select(provider, p, plugin)
}

func (a *App) buildProvider(p models.Project) (firmware.Provider, error) {
	// Test/injected managers and legacy callers retain their provider seam.
	if a.compiler == nil {
		return a.builds.Provider, nil
	}
	d, err := a.registry.Get(p.PluginID)
	if err != nil {
		return nil, fmt.Errorf("Unknown keyboard plugin")
	}
	provider, pack, installed, err := a.compiler.Provider(p, d.Descriptor())
	if err != nil {
		return nil, err
	}
	if pack != nil && !installed {
		options, affirmative := a.compilerDownloadQuestion(hostruntime.GOOS, pack)
		ask := a.downloadConfirmation
		if ask == nil {
			ask = func(options runtime.MessageDialogOptions) (string, error) {
				return runtime.MessageDialog(a.ctx, options)
			}
		}
		answer, err := ask(options)
		if err != nil {
			return nil, err
		}
		if answer != affirmative {
			return nil, fmt.Errorf("Native environment download cancelled.")
		}
	}
	return provider, nil
}

func (a *App) compilerDownloadQuestion(platform string, pack *compilation.EnvironmentPackage) (runtime.MessageDialogOptions, string) {
	affirmative, negative := a.tr("Download and build"), a.tr("Cancel")
	// Windows and Linux QuestionDialog ignore custom labels and return canonical
	// Yes/No, even when the native buttons are displayed in the user's language.
	if platform == "windows" || platform == "linux" {
		affirmative, negative = "Yes", "No"
	}
	return runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: a.tr("Prepare integrated compiler"), Message: a.tr("The first build downloads {0} MiB and installs about {1} GiB of tools. Additional working space is needed during preparation and compilation. This environment will be reused. Continue?", fmt.Sprintf("%.0f", float64(pack.DownloadBytes)/(1<<20)), fmt.Sprintf("%.1f", float64(pack.UnpackedBytes)/(1<<30))), Buttons: []string{affirmative, negative}, DefaultButton: negative, CancelButton: negative}, affirmative
}

func (a *App) StartEnvironmentAction(action string, p models.Project, fromFolder bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	plugin, err := a.compilerPlugin(p)
	if err != nil {
		return err
	}
	if action != "install" && action != "repair" && action != "verify" && action != "clear-cache" && action != "remove" {
		return fmt.Errorf("Invalid environment action")
	}
	if fromFolder && action != "install" && action != "repair" {
		return fmt.Errorf("Invalid environment action")
	}
	if !a.operation.TryLock() {
		return fmt.Errorf("Wait for the active firmware or environment operation.")
	}
	unlock := true
	defer func() {
		if unlock {
			a.operation.Unlock()
		}
	}()
	if b := a.builds.Current(); b != nil && b.Status == "running" {
		return fmt.Errorf("Wait for or cancel the current build.")
	}
	directory := ""
	if fromFolder {
		directory, err = runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: a.tr("Choose compiler package folder")})
		if err != nil || directory == "" {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 45*time.Minute)
	a.environmentCancel = cancel
	done := make(chan struct{})
	a.environmentDone = done
	a.compiler.Begin(action)
	unlock = false
	go func() {
		defer close(done)
		defer a.operation.Unlock()
		defer cancel()
		_ = a.compiler.Run(ctx, action, directory, p, plugin)
	}()
	return nil
}

func (a *App) CancelEnvironmentAction() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.environmentCancel != nil {
		a.environmentCancel()
	}
}
