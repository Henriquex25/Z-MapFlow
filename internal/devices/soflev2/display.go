package soflev2

import "z-mapflow/internal/zmkmodules/statussync"

// The upstream Sofle SSD1306 overlay sets both scan-direction flags. Reversing
// both rotates the selected half 180 degrees without changing its status screen.
func oledRotationFiles() map[string]string {
	return map[string]string{
		"zephyr/module.yml":                            "name: zmapflow_sofle\nbuild:\n  settings:\n    board_root: .\n    snippet_root: .\n",
		"snippets/zmapflow-oled-flip-180/snippet.yml":  "name: zmapflow-oled-flip-180\nappend:\n  EXTRA_DTC_OVERLAY_FILE: flip.overlay\n",
		"snippets/zmapflow-oled-flip-180/flip.overlay": "/* SPDX-License-Identifier: MIT */\n&oled {\n    /delete-property/ segment-remap;\n    /delete-property/ com-invdir;\n};\n",
	}
}

// Portrait rendering uses LVGL 9 and is offered only on the current ZMK profile.
// Snippets keep orientation/style in existing per-target project metadata.
func portraitDisplayFiles() map[string]string {
	files := statussync.Files()
	for name, config := range map[string]string{
		"zmapflow-oled-portrait":          "CONFIG_ZMAPFLOW_OLED_PORTRAIT=y\n",
		"zmapflow-oled-layer-number":      "CONFIG_ZMAPFLOW_OLED_LAYER_STYLE=1\n",
		"zmapflow-oled-layer-name-number": "CONFIG_ZMAPFLOW_OLED_LAYER_STYLE=2\n",
	} {
		base := "snippets/" + name + "/"
		files[base+"snippet.yml"] = "name: " + name + "\nappend:\n  EXTRA_CONF_FILE: display.conf\n"
		files[base+"display.conf"] = config
	}
	return files
}
