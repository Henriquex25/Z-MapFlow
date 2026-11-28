# ARM display smoke test

This runs the actual `module/screen.c`, pinned Zephyr/LVGL and their allocator on QEMU Cortex-M3 with a monochrome 128×32 dummy display. Only ZMK event delivery, radio state and battery are stubs. It exercises initial waiting state, 100 updates and stale state. It does not validate a physical OLED, radio or UF2 transfer.

Use the same Zephyr workspace/SDK as the Sofle dongle build, with `ZEPHYR_BASE` pointing to its `zephyr` directory. The app restricts module discovery to LVGL and CMSIS so a personal configuration's board/shield files are not loaded.

```sh
west build -p always -b qemu_cortex_m3 -s /path/to/z-mapflow/internal/zmkmodules/statussync/testdata/display -d /tmp/zmapflow-display-smoke
west build -d /tmp/zmapflow-display-smoke -t run
```

Expect `POOL=8192 DISPLAY_READY=1` and `SCREEN_OK`. The test initializes the same monochrome theme as ZMK, compares the screen's colors to a native root, checks inversion, the standard Montserrat 16/12 fonts, USB/Bluetooth symbols, battery and nonoverlapping 128×32 layout, then exercises 100 updates and stale state. QEMU stays idle after the marker; exit with Ctrl+A, X. The default comes from the real synchronization module Kconfig. The former 2048-byte configuration failed during screen creation. An explicit `-DCONFIG_LV_Z_MEM_POOL_SIZE=2048` reproduces insufficient allocation; production module CMake now rejects that size instead of building it.

## Portrait screen

Build with `-DCONFIG_ZMAPFLOW_OLED_PORTRAIT=y -DCONFIG_ZMAPFLOW_OLED_LAYER_STYLE=2` after `--` to exercise the actual software rotation and six-label 32×128 screen. Style 0 is name, 1 number, 2 name and number. The portrait default heap is 12288 bytes; its production CMake enforces that minimum. The test uses UTF-8, matching ZMK, so symbol glyphs are rendered as icons.

The assertions cover the portrait font and standard symbol fallback, bounds, style visibility, missing-name fallback, waiting/stale state and circular animations. `FRAME=` dumps 512 bytes from the actual flush buffer (128×32, vertical tiles, MSB first in this dummy driver) for pixel inspection. `ZMS_SCREEN_SMOKE` exposes that buffer only in this test build. Host tests additionally cover every rotated pixel, both monochrome polarities, both bit orders and both packing layouts. Emulation does not establish physical panel polarity, reading direction or radio behavior.

Run the original horizontal test again without the portrait flags to check the relay screen remains compatible. The production module is also compiled on current half-central Sofle profiles: local state on the central, connection/battery only on its peripheral. The relay itself remains opt-in.

The regression cases measure BASE with the configured portrait font, require no active animation for that fitting name, and then require circular scrolling for a longer name. A portrait build with `-DCONFIG_ZMAPFLOW_STATUS_SYNC=n` checks disconnect/connect/disconnect using only connection icons and battery, with layer text/icons hidden. Portrait pixel tests reflect the reading direction corrected after the author's hardware feedback.

## Battery-first 14px portrait layout

Portrait now uses the generated 8px-advance/14px-design font in `module/portrait_font.c`, with Montserrat 14 fallback for ZMK symbols. Tests require every label to use this font, every printable ASCII glyph to advance 8px and all glyph bounds (including battery/USB/check/X) to fit its 16px line. BASE and 100% must remain static within 32px. Battery/percentage precede connection; disconnect/connect/relay expiry must not shift those rows. The configured name-and-number layout fits seven BLE rows with 2px gaps; the six-row BLE layout has 5px gaps. USB omits the unused profile/status row, moving the keyboard/layer up by one line plus gap while keeping battery/output anchored. Repeated USB/BLE transitions check that no blank row returns; `USB_FRAME` and `UNIFORM_FRAME` capture each mode.

Regenerate deterministically from the pinned upstream LVGL source:

```sh
python3 scripts/generate_oled_font.py /path/to/lvgl/src/font/lv_font_unscii_16.c internal/zmkmodules/statussync/module/portrait_font.c
python3 scripts/generate_oled_font.py --check /path/to/lvgl/src/font/lv_font_unscii_16.c internal/zmkmodules/statussync/module/portrait_font.c
```

The generator checks the upstream SHA-256, retains one column from each doubled pair, resamples whole-line coordinates from 17 to 15 rows plus 1px top padding and packs 1bpp glyphs. This keeps punctuation/descenders aligned and retains at least one row of every doubled horizontal stroke. `scripts/test_oled_font.py` covers non-byte-aligned row conversion and malformed inputs. The module carries the original LVGL MIT notice in LICENSE-LVGL.txt. Firmware source/export includes both font and notice.
