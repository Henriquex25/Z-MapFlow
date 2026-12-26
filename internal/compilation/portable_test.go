package compilation

import (
	"testing"
	"z-mapflow/internal/nativeenv"
)

func TestPortableCompilerKeepsDestinationPathsAndResolvesHostPackage(t *testing.T) {
	s, p, plugin, _ := fixture(t)
	s.prefs.LocalDirectories = map[string]string{"local": "destination-only-path"}
	if err := s.ImportPreferences(PortablePreferences{Provider: "native", EnvironmentID: "foreign-platform-pin", Platform: "other/architecture"}, p, plugin); err != nil {
		t.Fatal(err)
	}
	prefs := s.ExportPreferences()
	if prefs.Provider != "native" || prefs.EnvironmentID != s.Packages[0].ID || prefs.Platform != nativeenv.HostPlatform() {
		t.Fatal(prefs)
	}
	if s.prefs.LocalDirectories["local"] != "destination-only-path" {
		t.Fatal("destination paths replaced")
	}
}

func TestPortableCompilerNeverFallsBackWhenPinUnavailable(t *testing.T) {
	s, p, plugin, _ := fixture(t)
	if err := s.ImportPreferences(PortablePreferences{Provider: "native", EnvironmentID: "missing-pin", Platform: nativeenv.HostPlatform()}, p, plugin); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Provider(p, plugin); err == nil {
		t.Fatal("missing native environment silently substituted")
	}
	if s.ExportPreferences().Provider != "native" {
		t.Fatal("native selection lost")
	}
}
