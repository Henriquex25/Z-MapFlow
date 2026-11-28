package firmware

import (
	"strings"
	"testing"
	"z-mapflow/internal/keymap"
	"z-mapflow/internal/models"
	"z-mapflow/internal/project"
)

func TestPortraitDisplayTargetsAndRoundTrip(t *testing.T) {
	for _, profile := range []string{"nice_nano_v2", "nice_nano_v2_dongle", "xiao_ble_dongle"} {
		for _, style := range []string{"", "zmapflow-oled-layer-number", "zmapflow-oled-layer-name-number"} {
			t.Run(profile+"/"+style, func(t *testing.T) {
				r, p := fixture(t)
				p.VariantID = profile
				snippets := []string{project.PortraitSnippet, "zmapflow-oled-flip-180"}
				if style != "" {
					snippets = append(snippets, style)
				}
				p.BuildTargets = []models.BuildTarget{{TargetID: "right", Snippets: snippets}}
				d, _ := r.Get(p.PluginID)
				plugin := d.Descriptor()
				v, _ := project.Variant(p, plugin)
				files, err := Generate(p, r)
				if err != nil {
					t.Fatal(err)
				}
				generated := map[string]string{}
				for _, f := range files {
					generated[f.Name] = f.Content
				}
				if !strings.Contains(generated["zmapflow-status/portrait.c"], "portrait_flush") {
					t.Fatal("missing rotation implementation")
				}
				for _, target := range v.Targets {
					effective := project.EffectiveTargetSettings(p, target)
					flags := strings.Join(effective.CMakeArgs, " ")
					if target.ID == "right" {
						if !strings.Contains(flags, "-DCONFIG_ZMK_DISPLAY_STATUS_SCREEN_CUSTOM=y") || !strings.Contains(flags, "-DCONFIG_ZMK_DISPLAY_STATUS_SCREEN_BUILT_IN=n") {
							t.Fatal("screen not managed", flags)
						}
					} else if strings.Contains(flags, "-DCONFIG_ZMK_DISPLAY_STATUS_SCREEN_CUSTOM=y") {
						t.Fatal("portrait leaked to another target", target.ID)
					}
				}
				imported, err := keymap.ImportBuildMatrix(generated["build.yaml"], p, r)
				if err != nil {
					t.Fatal(err)
				}
				if err := project.Validate(imported, r); err != nil {
					t.Fatal(err)
				}
				settings := project.TargetSettings(imported, "right")
				if len(settings.CMakeArgs) != 0 {
					t.Fatal("managed screen flags became user overrides", settings.CMakeArgs)
				}
				portrait, n := project.PortraitStyle(settings)
				_, want := project.PortraitStyle(p.BuildTargets[0])
				if !portrait || n != want {
					t.Fatal("style lost on import", settings)
				}
				p.Options.Display = false
				for _, target := range v.Targets {
					for _, s := range project.EffectiveTargetSettings(p, target).Snippets {
						if s == project.PortraitSnippet || strings.HasPrefix(s, "zmapflow-oled-layer-") {
							t.Fatal("disabled display still enables portrait")
						}
					}
				}
				if len(p.BuildTargets[0].Snippets) != len(snippets) {
					t.Fatal("source mutated")
				}
			})
		}
	}
}
func TestRejectInvalidPortraitSettings(t *testing.T) {
	r, p := fixture(t)
	d, _ := r.Get(p.PluginID)
	plugin := d.Descriptor()
	for _, tc := range []struct {
		profile, target string
		snippets        []string
	}{
		{"nice_nano_v2_legacy", "right", []string{project.PortraitSnippet}},
		{"nice_nano_v2_dongle", "dongle", []string{project.PortraitSnippet}},
		{"nice_nano_v2", "settings_reset", []string{project.PortraitSnippet}},
		{"nice_nano_v2", "left", []string{"zmapflow-oled-layer-number"}},
		{"nice_nano_v2", "left", []string{project.PortraitSnippet, "zmapflow-oled-layer-number", "zmapflow-oled-layer-name-number"}},
	} {
		p.VariantID = tc.profile
		p.BuildTargets = []models.BuildTarget{{TargetID: tc.target, Snippets: tc.snippets}}
		if project.ValidateBuild(p, plugin) == nil {
			t.Fatalf("accepted invalid portrait: %+v", tc)
		}
	}
	p.VariantID = "nice_nano_v2"
	p.BuildTargets = []models.BuildTarget{{TargetID: "left", Snippets: []string{project.PortraitSnippet}, CMakeArgs: []string{"-DCONFIG_ZMK_DISPLAY_STATUS_SCREEN_BUILT_IN=y"}}}
	if project.ValidateBuild(p, plugin) == nil {
		t.Fatal("accepted conflicting screen")
	}
	p.BuildTargets = nil
	p.ExtraConfig = "CONFIG_ZMAPFLOW_OLED_PORTRAIT=y"
	if project.Validate(p, r) == nil {
		t.Fatal("accepted global portrait flag")
	}
}
