package project

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"z-mapflow/internal/models"
	"z-mapflow/internal/storage"
)

var snippetName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
var cmakeArg = regexp.MustCompile(`^-D([A-Za-z_][A-Za-z0-9_]*)(?::[A-Za-z]+)?=(.*)$`)
var headerName = regexp.MustCompile(`^[A-Za-z0-9_./-]+\.h$`)

func TargetSettings(p models.Project, id string) models.BuildTarget {
	for _, settings := range p.BuildTargets {
		if settings.TargetID == id {
			return settings
		}
	}
	return models.BuildTarget{TargetID: id}
}

// EffectiveTargetSettings composes fixed hardware requirements with user flags.
// Managed values are emitted last and validated before a build is accepted.
func EffectiveTargetSettings(p models.Project, target models.Target) models.BuildTarget {
	settings := TargetSettings(p, target.ID)
	managed := map[string]string{}
	for name, value := range target.Config {
		managed[name] = value
	}
	for name, value := range PortraitDisplayConfig(p, target) {
		managed[name] = value
	}
	for name, value := range DonglePowerConfig(p, target) {
		managed[name] = value
	}
	if !p.Options.Display {
		kept := []string{}
		for _, s := range settings.Snippets {
			if s != PortraitSnippet && s != "zmapflow-oled-layer-number" && s != "zmapflow-oled-layer-name-number" {
				kept = append(kept, s)
			}
		}
		settings.Snippets = kept
	}
	args := []string{}
	for _, arg := range settings.CMakeArgs {
		parts := cmakeArg.FindStringSubmatch(arg)
		if len(parts) > 0 {
			if target.Kind == "dongle" && parts[1] == "CONFIG_ZMK_IDLE_SLEEP_TIMEOUT" && managed["CONFIG_ZMK_SLEEP"] != "y" {
				continue
			}
			if _, exists := managed[parts[1]]; exists {
				continue
			}
		}
		args = append(args, arg)
	}
	names := make([]string, 0, len(managed))
	for name := range managed {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		args = append(args, "-D"+name+"="+managed[name])
	}
	settings.CMakeArgs = args
	return settings
}

func ValidateBuild(p models.Project, plugin models.Plugin) error {
	variant, err := Variant(p, plugin)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, settings := range p.BuildTargets {
		found := false
		var definition models.Target
		for _, target := range variant.Targets {
			if target.ID == settings.TargetID {
				found = true
				definition = target
			}
		}
		if !found || seen[settings.TargetID] {
			return fmt.Errorf("alvo de compilação inválido ou duplicado: %s", settings.TargetID)
		}
		seen[settings.TargetID] = true
		used := map[string]bool{}
		portrait, _ := PortraitStyle(settings)
		styleCount := 0
		for _, snippet := range settings.Snippets {
			if snippet == PortraitSnippet || snippet == "zmapflow-oled-layer-number" || snippet == "zmapflow-oled-layer-name-number" {
				supported := false
				for _, feature := range variant.Features {
					supported = supported || feature == "oled-portrait"
				}
				if !supported || (definition.Kind != "" && definition.Kind != "keyboard") {
					return fmt.Errorf("Portrait OLED requires a supported current ZMK keyboard target.")
				}
				if snippet != PortraitSnippet {
					styleCount++
				}
				if !portrait || styleCount > 1 {
					return fmt.Errorf("Choose one layer label style for a portrait OLED.")
				}
			}
			if snippet == "zmapflow-oled-flip-180" {
				supported := false
				for _, feature := range variant.Features {
					supported = supported || feature == "oled-rotate-180"
				}
				if !supported || (definition.Kind != "" && definition.Kind != "keyboard") {
					return fmt.Errorf("OLED rotation requires a supported keyboard display target.")
				}
			}
			if !snippetName.MatchString(snippet) || used[snippet] {
				return fmt.Errorf("snippet inválido ou duplicado: %s", snippet)
			}
			used[snippet] = true
		}
		used = map[string]bool{}
		for _, arg := range settings.CMakeArgs {
			parts := cmakeArg.FindStringSubmatch(arg)
			if len(parts) == 0 || strings.ContainsAny(arg, "\x00\n\r") {
				return fmt.Errorf("argumento CMake inválido: use -DNOME=valor")
			}
			name := parts[1]
			if definition.Kind == "dongle" {
				if name == "CONFIG_ZMK_SLEEP" && parts[2] != "y" && parts[2] != "n" {
					return fmt.Errorf("Dongle sleep must be y or n.")
				}
				if name == "CONFIG_ZMK_IDLE_SLEEP_TIMEOUT" {
					n, err := strconv.Atoi(parts[2])
					if err != nil || n < MinSleepTimeoutMs || n > MaxSleepTimeoutMs {
						return fmt.Errorf("Use a sleep timeout between 1 second and 24 hours.")
					}
				}
			}
			if strings.HasPrefix(name, "CONFIG_ZMAPFLOW_OLED_") {
				return fmt.Errorf("Use the OLED orientation controls instead of manual portrait flags.")
			}
			if value, managed := PortraitDisplayConfig(p, definition)[name]; managed && value != parts[2] {
				return fmt.Errorf("%s: %s=%s is required for the portrait screen", definition.Name, name, value)
			}
			if name == "CONFIG_ZMAPFLOW_STATUS_SYNC" {
				return fmt.Errorf("use a opção de sincronização de estado em Configurações")
			}
			if definition.Role == "peripheral" {
				if value, managed := StatusSyncDisplayConfig(p)[name]; managed && value != parts[2] {
					return fmt.Errorf("%s: %s=%s é obrigatório para este perfil de hardware", definition.Name, name, value)
				}
			}
			if value, managed := definition.Config[name]; managed && value != parts[2] {
				return fmt.Errorf("%s: %s=%s é obrigatório para este perfil de hardware", definition.Name, name, value)
			}
			if used[name] {
				return fmt.Errorf("argumento CMake duplicado: %s", name)
			}
			used[name] = true
			// These identify hardware or replace the application's generated sources.
			switch name {
			case "BOARD", "SHIELD", "ZMK_CONFIG", "APPLICATION_SOURCE_DIR", "CMAKE_HOME_DIRECTORY", "CONF_FILE", "EXTRA_CONF_FILE", "DTC_OVERLAY_FILE", "EXTRA_DTC_OVERLAY_FILE":
				return fmt.Errorf("%s é definido pelo perfil de hardware; use flags CONFIG_ ou snippets", name)
			}
		}
	}
	total := 0
	for name, content := range p.Headers {
		if !storage.SafeRelative(name) || !headerName.MatchString(name) || strings.HasPrefix(name, "dt-bindings/") || strings.HasPrefix(name, "zephyr/") || strings.HasPrefix(name, "input/") {
			return fmt.Errorf("nome de header inválido: %s", name)
		}
		if _, exists := plugin.Files[name]; exists {
			return fmt.Errorf("header conflita com arquivo do plugin: %s", name)
		}
		if _, exists := variant.Files[name]; exists {
			return fmt.Errorf("header conflita com arquivo da variante: %s", name)
		}
		total += len(content)
		if total > 4*1024*1024 {
			return fmt.Errorf("headers excedem 4 MB")
		}
	}
	return nil
}
