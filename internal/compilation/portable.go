package compilation

import (
	"fmt"
	"path/filepath"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
	"z-mapflow/internal/storage"
)

// PortablePreferences excludes host paths, installations and download consent.
// An environment pin is reused on the same platform; other platforms resolve
// their own package for the project's pinned ZMK revision.
type PortablePreferences struct {
	Provider      string `json:"provider"`
	EnvironmentID string `json:"environmentId,omitempty"`
	Platform      string `json:"platform"`
}

func (p PortablePreferences) Validate() error {
	if p.Provider != "docker" && p.Provider != "native" {
		return fmt.Errorf("Invalid compiler provider")
	}
	if p.Platform == "" {
		return fmt.Errorf("Invalid compiler platform")
	}
	return nil
}

func (s *Service) ExportPreferences() PortablePreferences {
	s.mu.Lock()
	defer s.mu.Unlock()
	return PortablePreferences{Provider: s.prefs.Provider, EnvironmentID: s.prefs.EnvironmentID, Platform: nativeenv.HostPlatform()}
}

// ImportPreferences deliberately retains native selection even when this host
// cannot build it. Provider() then explains the incompatibility, without falling
// back to another compiler or granting permission to download tools.
func (s *Service) ImportPreferences(p PortablePreferences, project models.Project, plugin models.Plugin) error {
	if err := p.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.prefs
	next.Provider = p.Provider
	next.EnvironmentID = ""
	if p.Platform == nativeenv.HostPlatform() {
		next.EnvironmentID = p.EnvironmentID
	}
	previous := s.prefs
	s.prefs = next
	if next.Provider == "native" && next.EnvironmentID == "" {
		if pack, _, err := s.candidate(project, plugin); err == nil {
			next.EnvironmentID = pack.ID
		}
	}
	s.prefs = previous
	if err := storage.AtomicJSON(filepath.Join(s.Root, "compilation.json"), next); err != nil {
		return err
	}
	s.prefs = next
	return nil
}
