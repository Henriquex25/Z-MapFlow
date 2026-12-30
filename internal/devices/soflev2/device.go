package soflev2

import (
	"fmt"
	"z-mapflow/internal/devices"
	"z-mapflow/internal/models"
	"z-mapflow/internal/zmkmodules/resetbootloader"
)

type Device struct{}

func NewDevice() devices.KeyboardDevice { return &Device{} }
func (d *Device) GetIdentifier() string { return "sofle_v2" }
func (d *Device) GetName() string       { return "Sofle v2" }

// Binding order follows ZMK v0.3 app/boards/shields/sofle/sofle.dtsi.
// 58 switches + 2 encoder push buttons = 60 positions.
func (d *Device) Descriptor() models.Plugin {
	p := models.Plugin{
		ContractVersion: 1, ID: d.GetIdentifier(), Version: "1.0.0", Name: d.GetName(), KeymapName: "sofle", KeyCount: 60,
		Width: 16, Height: 6.95, ZMKRevision: "v0.3.0", BuildImage: "zmkfirmware/zmk-build-arm:3.5",
		Config:       "CONFIG_EC11=y\nCONFIG_EC11_TRIGGER_GLOBAL_THREAD=y\n",
		Overlay:      "&left_encoder { status = \"okay\"; };\n&right_encoder { status = \"okay\"; };\n",
		Capabilities: []string{"layers", "macros", "combos", "hold-tap", "tap-dance", "encoders", "bluetooth", "display", "pointing"},
		Sensors: []models.SensorAction{
			{ID: "encoder_left", Label: "Left encoder", CodeCW: "&kp C_VOL_UP", CodeCCW: "&kp C_VOL_DN", CodeClick: "&kp C_MUTE", ClickKeymapIndex: 42},
			{ID: "encoder_right", Label: "Right encoder", CodeCW: "&kp PG_UP", CodeCCW: "&kp PG_DN", CodeClick: "&kp C_PP", ClickKeymapIndex: 43},
		},
		Variants: []models.Variant{{ID: "nice_nano_v2", Name: "nice!nano v2 / compatible SuperMini", UF2Family: 0xADA52840,
			BootloaderBoards: []string{"nRF52840", "nrf52840", "Nice!Nano", "nice_nano"},
			Instructions:     "Connect one half by USB and press RESET twice quickly. Wait for the UF2 volume and select the connected half. SuperMini compatibility depends on the bootloader and wiring used in your build.",
			Targets:          []models.Target{{ID: "left", Role: "central", Name: "Left", Board: "nice_nano_v2", Shield: "sofle_left", Artifact: "sofle-left.uf2"}, {ID: "right", Role: "peripheral", Name: "Right", Board: "nice_nano_v2", Shield: "sofle_right", Artifact: "sofle-right.uf2"}},
		}},
	}
	offsets := []float64{0.5, 0.5, 0.25, 0, 0.25, 0.5}
	add := func(index int, x, y float64, sensor string) {
		p.Positions = append(p.Positions, models.Position{ID: fmt.Sprintf("key-%d", index), KeymapIndex: index, X: x, Y: y, Width: 1, Height: 1, SensorID: sensor})
	}
	for row := 0; row < 3; row++ {
		for col := 0; col < 12; col++ {
			if col < 6 {
				add(row*12+col, float64(col), float64(row)+offsets[col], "")
			} else {
				add(row*12+col, float64(col+4), float64(row)+offsets[11-col], "")
			}
		}
	}
	for col := 0; col < 6; col++ {
		add(36+col, float64(col), 3+offsets[col], "")
	}
	add(42, 6.25, 2.7, "encoder_left")
	add(43, 8.2, 2.7, "encoder_right")
	for col := 0; col < 6; col++ {
		add(44+col, float64(col+10), 3+offsets[5-col], "")
	}
	// Thumb switch centres from the official Sofle_v2 PCB (SW30..SW26).
	// Reference: josefadamcik/SofleKeyboard, Sofle_v2/PCB/SofleKeyboard.kicad_pcb.
	// The PCB describes the right half; mirror around the canvas centre for left.
	// Add 0.8u below the physical coordinates to clear the simplified main rows
	// and encoder controls, including wrapped action labels. Convert KiCad angles
	// to CSS rotation about the key centre; binding order is unchanged.
	thumbs := []struct{ x, y, height, rotation float64 }{
		{177.5, 123.7, 1, 0},
		{158.5, 121.2, 1, 0},
		{139.5, 123.8, 1, 0},
		{117.6, 128.4, 1, -23},
		{96.7, 133.41, 1.5, -30},
	}
	for col, thumb := range thumbs {
		rightCentre := 10.5 + (thumb.x-120.5)/19
		centreY := 1.3 + (thumb.y-45.01)/19
		leftIndex, rightIndex := 50+col, 59-col
		add(leftIndex, 16-rightCentre-.5, centreY-thumb.height/2, "")
		p.Positions[len(p.Positions)-1].Height = thumb.height
		p.Positions[len(p.Positions)-1].Rotation = -thumb.rotation
		add(rightIndex, rightCentre-.5, centreY-thumb.height/2, "")
		p.Positions[len(p.Positions)-1].Height = thumb.height
		p.Positions[len(p.Positions)-1].Rotation = thumb.rotation
	}

	legacy := p.Variants[0]
	legacy.ID = "nice_nano_v2_legacy"
	legacy.Name = "nice!nano v2 / SuperMini — ZMK 0.3"
	legacy.ZMKRevision = p.ZMKRevision
	legacy.BuildImage = p.BuildImage
	modern := p.Variants[0]
	modern.Name = "nice!nano v2 / SuperMini — current ZMK"
	modern.Features = []string{"layer-locking"}
	modern.ZMKRevision = "4dd95d7840eb3d5a3f59bb29fbf1ab054715ef85"
	modern.BuildImage = "zmkfirmware/zmk-build-arm:4.1"
	modern.Targets = append([]models.Target(nil), modern.Targets...)
	for i := range modern.Targets {
		modern.Targets[i].Board = "nice_nano@2.0.0//zmk"
	}
	for _, v := range []*models.Variant{&modern, &legacy} {
		v.Features = append(v.Features, "pairing-migration", "oled-rotate-180")
		v.Files = oledRotationFiles()
		v.Targets = append(append([]models.Target{}, v.Targets...), models.Target{ID: "settings_reset", Kind: "settings-reset", Name: "Reset pairing", Board: v.Targets[0].Board, Shield: "settings_reset", Artifact: "sofle-settings-reset.uf2", Config: map[string]string{"CONFIG_ZMK_SETTINGS_RESET_ON_START": "y"}})
		for i := range v.Targets {
			v.Targets[i].Controller = "nice_nano_v2"
		}
		for i := 0; i < 2; i++ {
			central := "n"
			if v.Targets[i].Role == "central" {
				central = "y"
			}
			v.Targets[i].Config = map[string]string{"CONFIG_ZMK_SPLIT": "y", "CONFIG_ZMK_SPLIT_ROLE_CENTRAL": central}
		}
	}
	// Include the XIAO reset on current profiles so a retired mixed-board dongle
	// can be cleaned safely when returning to a half-central setup.
	modern.Targets = append(modern.Targets, models.Target{ID: "settings_reset_xiao", Controller: "xiao_ble", Kind: "settings-reset", Name: "Reset XIAO pairing", Board: "xiao_ble//zmk", Shield: "settings_reset", Artifact: "sofle-xiao-settings-reset.uf2", Config: map[string]string{"CONFIG_ZMK_SETTINGS_RESET_ON_START": "y"}})
	modern.Features = append(modern.Features, "oled-portrait")
	for name, content := range portraitDisplayFiles() {
		modern.Files[name] = content
	}
	modern.BootloaderBoards = append(append([]string{}, modern.BootloaderBoards...), "XIAO", "Seeed")
	dongle := dongleVariant(modern)
	xiao := dongleVariant(modern)
	xiao.ID = "xiao_ble_dongle"
	xiao.Name = "XIAO nRF52840 dongle + nice!nano v2 / SuperMini halves (experimental)"
	xiao.Targets[0].Board = "xiao_ble//zmk"
	xiao.Targets[0].Controller = "xiao_ble"
	xiao.Instructions = "Mixed-controller setup: use a Seeed Studio XIAO nRF52840 as USB dongle and nice!nano v2-compatible controllers in both halves. Double-press RESET on the connected controller to open its UF2 bootloader. Select the actual device; the app selects its matching reset firmware. Return to a current ZMK half-central profile before using a legacy profile. Physical validation of this combination is pending."
	p.Variants = []models.Variant{modern, legacy, dongle, xiao}
	for i := range p.Variants {
		v := &p.Variants[i]
		v.Features = append(v.Features, "sequential-reset-flash")
		// Every reset, including the legacy profile, needs the bootloader module.
		for name, content := range resetbootloader.Files() {
			v.Files[name] = content
		}
		if v.ID == "nice_nano_v2_legacy" {
			v.Files["zephyr/module.yml"] = "name: zmapflow_sofle\nbuild:\n  cmake: zmapflow-reset\n  kconfig: zmapflow-reset/Kconfig\n  settings:\n    board_root: .\n    snippet_root: .\n"
		}
		for j := range v.Targets {
			if v.Targets[j].Kind == "settings-reset" {
				v.Targets[j].Config["CONFIG_ZMAPFLOW_RESET_BOOTLOADER"] = "y"
			}
		}
	}

	for i := range p.Positions {
		if p.Positions[i].SensorID != "" {
			p.Positions[i].Width = 1.6
			p.Positions[i].Height = 1.8
		}
	}
	return p
}
func (d *Device) GetDefaultLayout() models.KeyboardLayout {
	codes := []string{
		"ESC", "N1", "N2", "N3", "N4", "N5", "N6", "N7", "N8", "N9", "N0", "MINUS",
		"TAB", "Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P", "BSPC",
		"LCTRL", "A", "S", "D", "F", "G", "H", "J", "K", "L", "SEMI", "SQT",
		"LSHFT", "Z", "X", "C", "V", "B", "C_MUTE", "C_PP", "N", "M", "COMMA", "DOT", "FSLH", "RSHFT",
		"LGUI", "LALT", "LCTRL", "SPACE", "RET", "SPACE", "RCTRL", "RALT", "RGUI", "DEL",
	}
	keys := make([]models.KeyAction, len(codes))
	for i, c := range codes {
		keys[i] = models.KeyAction{KeymapIndex: i, Code: "&kp " + c, Label: c}
	}
	return models.KeyboardLayout{Name: d.GetName(), Layers: []models.LayerData{{ID: "base", Name: "Base", Keys: keys, Sensors: d.Descriptor().Sensors}}, Macros: []models.Macro{}, Combos: []models.Combo{}, Behaviors: []models.Behavior{}}
}
