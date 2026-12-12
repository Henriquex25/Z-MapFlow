package firmware

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"z-mapflow/internal/models"
	"z-mapflow/internal/nativeenv"
)

type Environment struct {
	Provider    string            `json:"provider"`
	ZMKRevision string            `json:"zmkRevision"`
	Image       string            `json:"image,omitempty"`
	CatalogID   string            `json:"catalogId,omitempty"`
	ToolchainID string            `json:"toolchainId,omitempty"`
	Components  map[string]string `json:"components,omitempty"`
}

type describedProvider interface {
	BuildEnvironment(models.Plugin) Environment
}

func environmentFor(provider Provider, plugin models.Plugin) Environment {
	if described, ok := provider.(describedProvider); ok {
		return described.BuildEnvironment(plugin)
	}
	return Environment{Provider: "docker", ZMKRevision: plugin.ZMKRevision, Image: plugin.BuildImage}
}

// Direct developer bundles predate the managed catalog and do not have its
// component inventory. Keep them distinct from both Docker and managed builds.
func (n NativePrototypeProvider) BuildEnvironment(plugin models.Plugin) Environment {
	env := Environment{Provider: "native-prototype", ZMKRevision: plugin.ZMKRevision}
	data, err := os.ReadFile(filepath.Join(n.BundleRoot, "bundle.json"))
	if err == nil {
		sum := sha256.Sum256(data)
		env.CatalogID = hex.EncodeToString(sum[:])
		var bundle nativeenv.Bundle
		if json.Unmarshal(data, &bundle) == nil {
			env.ToolchainID = bundle.ToolchainID
		}
	}
	return env
}

func environmentFingerprints(inputs map[string]string, env Environment) map[string]string {
	// Preserve pre-integration Docker histories. Native toolchain switches must
	// invalidate advice conservatively without changing Bluetooth topology.
	if env.Provider == "docker" {
		return inputs
	}
	for target, value := range inputs {
		sum := sha256.Sum256([]byte("native-flash-advice-v1\x00" + env.CatalogID + "\x00" + value))
		inputs[target] = hex.EncodeToString(sum[:])
	}
	return inputs
}

func readBuildEnvironment(dir string, expected Environment) (Environment, error) {
	if expected.Provider != "native" {
		return expected, nil
	}
	data, err := os.ReadFile(filepath.Join(dir, "native-environment.json"))
	if err != nil {
		return expected, err
	}
	var installed nativeenv.Installed
	if err = json.Unmarshal(data, &installed); err != nil {
		return expected, err
	}
	if installed.ID != expected.CatalogID || installed.Bundle.ZMKRevision != expected.ZMKRevision || (expected.ToolchainID != "" && installed.Bundle.ToolchainID != expected.ToolchainID) {
		return expected, fmt.Errorf("Native build environment does not match its pinned identity")
	}
	expected.ToolchainID = installed.Bundle.ToolchainID
	expected.Components = installed.Digests
	return expected, nil
}
