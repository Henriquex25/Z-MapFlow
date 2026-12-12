// Package compilation owns computer-local compiler preferences. Keyboard
// projects never contain host paths, provider choices or download permissions.
package compilation

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"z-mapflow/internal/firmware"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/storage"
)

//go:embed packages.json
var packageData []byte

type EnvironmentPackage struct {
	ID            string           `json:"id"`
	Platform      string           `json:"platform"`
	ZMKRevision   string           `json:"zmkRevision"`
	Boards        []string         `json:"boards"`
	ToolchainID   string           `json:"toolchainId"`
	Published     bool             `json:"published"`
	Source        nativeenv.Source `json:"source"`
	DownloadBytes int64            `json:"downloadBytes"`
	UnpackedBytes int64            `json:"unpackedBytes"`
}

type Preferences struct {
	Schema           int               `json:"schema"`
	Provider         string            `json:"provider"`
	EnvironmentID    string            `json:"environmentId,omitempty"`
	LocalDirectories map[string]string `json:"localDirectories,omitempty"`
}

type Operation struct {
	Action   string             `json:"action"`
	Status   string             `json:"status"`
	Progress nativeenv.Progress `json:"progress"`
	Error    string             `json:"error"`
}

type State struct {
	Busy          bool                `json:"busy"`
	Provider      string              `json:"provider"`
	EnvironmentID string              `json:"environmentId"`
	Package       *EnvironmentPackage `json:"package,omitempty"`
	Unsupported   string              `json:"unsupported,omitempty"`
	Store         nativeenv.Status    `json:"store"`
	Operation     Operation           `json:"operation"`
}

type Service struct {
	Root        string
	Environment *nativeenv.Manager
	Packages    []EnvironmentPackage
	mu          sync.Mutex
	prefs       Preferences
	operation   Operation
	store       nativeenv.Status
}

func New(root string) (*Service, error) {
	s := &Service{Root: root, Environment: &nativeenv.Manager{Root: filepath.Join(root, "native-environments")}, prefs: Preferences{Schema: 1, Provider: "docker"}}
	if err := json.Unmarshal(packageData, &s.Packages); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, "compilation.json"))
	if err == nil {
		err = json.Unmarshal(data, &s.prefs)
	}
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if s.prefs.Schema != 1 || (s.prefs.Provider != "docker" && s.prefs.Provider != "native") {
		return nil, fmt.Errorf("Invalid compiler preferences")
	}
	return s, nil
}

func (s *Service) candidate(p models.Project, plugin models.Plugin) (*EnvironmentPackage, nativeenv.Requirement, error) {
	req, err := firmware.NativeRequirement(p, firmware.BuildProfile(p, plugin))
	if err != nil {
		return nil, req, err
	}
	for _, pack := range s.Packages {
		if pack.Platform != req.Platform || pack.ZMKRevision != req.ZMKRevision {
			continue
		}
		// Retain the selected pin across app upgrades when it is still listed.
		if s.prefs.Provider == "native" && s.prefs.EnvironmentID != "" && pack.ID != s.prefs.EnvironmentID {
			continue
		}
		matched := true
		for _, board := range req.Boards {
			found := false
			for _, allowed := range pack.Boards {
				found = found || allowed == board
			}
			matched = matched && found
		}
		if matched {
			copy := pack
			copy.Boards = append([]string{}, pack.Boards...)
			return &copy, req, nil
		}
	}
	return nil, req, fmt.Errorf("No integrated environment supports this keyboard, ZMK revision and operating system. Use Docker.")
}

func (s *Service) State(p models.Project, plugin models.Plugin) State {
	s.mu.Lock()
	defer s.mu.Unlock()
	pack, _, err := s.candidate(p, plugin)
	state := State{Provider: s.prefs.Provider, EnvironmentID: s.prefs.EnvironmentID, Package: pack, Store: s.store, Operation: s.operation}
	if err != nil {
		state.Unsupported = err.Error()
	}
	return state
}

func (s *Service) Refresh() error {
	status, err := s.Environment.Inspect()
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.store = status
	s.mu.Unlock()
	return nil
}

func (s *Service) Begin(action string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.operation = Operation{Action: action, Status: "running"}
}

func (s *Service) Select(provider string, p models.Project, plugin models.Plugin) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if provider != "docker" && provider != "native" {
		return fmt.Errorf("Invalid compiler provider")
	}
	next := s.prefs
	if provider == "native" {
		pack, _, err := s.candidate(p, plugin)
		if err != nil {
			return err
		}
		next.EnvironmentID = pack.ID
	}
	next.Provider = provider
	if err := storage.AtomicJSON(filepath.Join(s.Root, "compilation.json"), next); err != nil {
		return err
	}
	s.prefs = next
	return nil
}

func (s *Service) Provider(p models.Project, plugin models.Plugin) (firmware.Provider, *EnvironmentPackage, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prefs.Provider == "docker" {
		return firmware.DockerProvider{}, nil, true, nil
	}
	pack, req, err := s.candidate(p, plugin)
	if err != nil {
		return nil, nil, false, err
	}
	manager := *s.Environment
	local := s.prefs.LocalDirectories[pack.ID]
	if local != "" && !pack.Published {
		manager.Client = LocalClient(local, pack.Source.URL)
	}
	lease, installedErr := manager.Acquire(pack.ID, req)
	installed := installedErr == nil
	if installed {
		_ = lease.Close()
	}
	if installedErr != nil && !errors.Is(installedErr, nativeenv.ErrNotInstalled) {
		return nil, pack, false, installedErr
	}
	if !installed && !pack.Published && local == "" {
		return nil, pack, false, fmt.Errorf("Integrated packages are not published yet. Install a prepared package folder in Application settings, or use Docker.")
	}
	return firmware.ManagedNativePrototypeProvider{Environment: &manager, Source: pack.Source, ToolchainID: pack.ToolchainID}, pack, installed, nil
}

// Run is called under the app's exclusive long-operation guard. No compiler
// choice can change halfway through an installation or build snapshot.
func (s *Service) Run(ctx context.Context, action, local string, p models.Project, plugin models.Plugin) (result error) {
	s.mu.Lock()
	pack, req, err := s.candidate(p, plugin)
	if err != nil {
		s.operation = Operation{Action: action, Status: "failed", Error: err.Error()}
		s.mu.Unlock()
		return err
	}
	s.operation = Operation{Action: action, Status: "running"}
	manager := *s.Environment
	// Published downloads must not be trapped by a prepared folder that was
	// moved/deleted after testing. An explicitly chosen folder still wins.
	if local == "" && !pack.Published {
		local = s.prefs.LocalDirectories[pack.ID]
	}
	if local != "" {
		manager.Client = LocalClient(local, pack.Source.URL)
	}
	s.mu.Unlock()
	defer func() {
		if err := s.Refresh(); err != nil && result == nil {
			result = err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.operation.Status = "success"
		if result != nil {
			s.operation.Status = "failed"
			s.operation.Error = result.Error()
			if ctx.Err() != nil {
				s.operation.Status = "cancelled"
				s.operation.Error = "Environment preparation cancelled."
			}
		}
	}()
	progress := func(p nativeenv.Progress) { s.mu.Lock(); s.operation.Progress = p; s.mu.Unlock() }
	switch action {
	case "install", "repair":
		if !pack.Published && local == "" {
			return fmt.Errorf("Integrated packages are not published yet. Choose a prepared package folder.")
		}
		_, result = manager.Install(ctx, pack.Source, req, action == "repair", progress)
		if result == nil && local != "" {
			s.mu.Lock()
			next := s.prefs
			next.LocalDirectories = map[string]string{}
			for k, v := range s.prefs.LocalDirectories {
				next.LocalDirectories[k] = v
			}
			next.LocalDirectories[pack.ID] = local
			result = storage.AtomicJSON(filepath.Join(s.Root, "compilation.json"), next)
			if result == nil {
				s.prefs = next
			}
			s.mu.Unlock()
		}
	case "verify":
		progress(nativeenv.Progress{Stage: "verify"})
		result = manager.Verify(ctx, pack.ID)
	case "clear-cache":
		progress(nativeenv.Progress{Stage: "cleanup"})
		result = manager.ClearCache()
	case "remove":
		progress(nativeenv.Progress{Stage: "cleanup"})
		result = manager.Remove(pack.ID)
	default:
		result = fmt.Errorf("Invalid environment action")
	}
	return result
}
