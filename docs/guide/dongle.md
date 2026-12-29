# Sofle v2 with a USB dongle

The experimental **nice!nano v2 / SuperMini — USB dongle central** profile uses three compatible nRF52840 controllers. Your two Sofle halves keep their existing matrix and encoders; a third, bare controller becomes the USB receiver. Initial pairing and typing have been tested by the author on a Sofle v2 with three compatible nRF52840 controllers; other hardware combinations remain unverified. Successful compilation does not establish that your controller, bootloader or radio setup is compatible.

| Device | Role | Firmware |
| --- | --- | --- |
| USB dongle | Central: keymap, behaviors and USB output | `sofle-dongle.uf2` |
| Left half | Bluetooth peripheral | `sofle-dongle-left.uf2` |
| Right half | Bluetooth peripheral | `sofle-dongle-right.uf2` |
| nice!nano/SuperMini devices, during migration only | Clear pairing and stored ZMK settings | `sofle-settings-reset.uf2` |
| XIAO dongle, when selected | Clear its pairing and stored ZMK settings | `sofle-xiao-settings-reset.uf2` |

This is a ZMK BLE receiver. It does not add support for proprietary 2.4 GHz dongles. A compatible nice!nano v2/SuperMini bootloader and pinout are required; a generic “Pro Micro” label alone is insufficient. The receiver uses USB power and needs no switches, encoders, OLED or matrix wiring.

![The combined cleanup and firmware guide offers USB dongle, left and right](/images/z-mapflow-topology-reset.png)

Example of combined cleanup and installation when changing the central. This image uses the actual UI with simulated build and workflow data; no physical controller was flashed.

By default, the halves show local battery/peripheral status. The optional synchronization below adds a firmware module that relays central state to both halves; the standard ZMK widgets alone do not provide that relay.

## A different controller for the dongle

Choose **XIAO nRF52840 dongle + nice!nano v2 / SuperMini halves** in Settings to use a **Seeed Studio XIAO nRF52840** receiver with the existing nice!nano-compatible halves. The original XIAO nRF52840 is supported by this build profile; this does not cover XIAO RP2040, ESP32, Plus variants or arbitrary boards sharing a name. No matrix or OLED wiring is required on the dongle. This combination has been compiled but still needs physical pairing/flash testing.

The dongle and halves do not need identical controllers, but the **board, bootloader and reset image must match each physical device**. This profile builds `xiao_ble//zmk` for the receiver and `nice_nano@2.0.0//zmk` for the halves. The flash wizard uses the selected device's controller identity when choosing its reset image. A UF2 family ID alone does not prove board compatibility, and a volume does not identify which half is connected.

For an unknown/external setup with a retired dongle, select its actual controller in the reset connection step. The app blocks sending an unidentified or unsupported reset and never treats that selection as a completed flash. After a controller replacement or external flash, report it using the existing workflow action.

ZMK's [official dongle guide](https://zmk.dev/docs/hardware-integration/dongle) permits BLE-capable ZMK boards. XIAO is a compact alternative with upstream ZMK support. Other dongles need verified board profiles and an appropriate flashing protocol; Nordic's stock nRF52840 USB Dongle is not a generic UF2 drive.

## Native dongle options

Under **Settings → Keyboard and firmware → Dongle options**:

- **Automatic sleep on the dongle** is off by default, independently of the halves. If enabled, **Dongle sleep timeout (minutes)** starts at 60 minutes and can be changed separately.
- **Fetch battery levels from both halves** enables ZMK's peripheral battery polling on the central.
- **Report peripheral batteries to Bluetooth hosts** enables the additional Bluetooth Battery Service and also enables fetching. Turning fetching off also disables reporting. It does not add battery reports to USB HID; host support for multiple batteries varies.
- **Split Bluetooth connection interval** offers 7.5 ms (default), 15 ms and 30 ms. Longer intervals reduce radio connection-event frequency while increasing response time. The app converts milliseconds to the 1.25 ms units used by `CONFIG_ZMK_SPLIT_BLE_PREF_INT`.

These controls preserve per-target Kconfig settings in the project and generated `build.yaml`. Rebuild and flash the dongle after changing them. They are independent of the optional layer/connection OLED relay. The existing Bluetooth profile count and Studio USB preset also apply to the central. Further flags and snippets remain available in advanced target settings; peripheral count and roles stay fixed to the physical topology. See [ZMK split settings](https://zmk.dev/docs/config/split).

With dongle sleep off, the receiver is explicitly built with `CONFIG_ZMK_SLEEP=n`, even when the halves or global advanced flags enable sleep. It remains available while powered. Changing this option requires only a dongle flash, without clearing pairing; the halves keep their own timeout.

::: warning Battery-powered dongle sleep
The supported bare receivers have no wake key. Sleeping disconnects both halves and can require physical RESET or power cycling to resume; keys on disconnected halves cannot wake the receiver. ZMK normally prevents deep sleep while it detects USB power. Leave this option off for an always-available receiver.
:::

## Enter the dongle bootloader with a combo

Create and expand a combo, choose two deliberate trigger positions, then select **Combo action → Behavior → Enter bootloader (&bootloader)**. No parameter is required. Save, build and flash the new keymap onto the dongle. When it is connected by USB and both halves are operational, press the combo to enter the **dongle's** UF2 bootloader; select that device in the app's flash wizard.

[ZMK documents reset/bootloader as source-specific](https://zmk.dev/docs/keymaps/behaviors/reset#split-keyboards): a normal key resets the half where it was pressed, while a combo runs the reset on the **central**, which is the dongle in this setup. A combo on a normal two-part keyboard instead targets its central half. Once the dongle is in its bootloader, typing stops until keyboard firmware runs again. Keep physical RESET available for first installation or recovery when the keyboard cannot send events.

## First setup

1. Export your project as a backup. In **Settings → Keyboard and firmware → Hardware variant**, choose the USB dongle profile. Your layers, bindings, macros, combos and behaviors stay in the project. The Studio USB preset moves to the new central if previously enabled. Target settings for devices absent from the selected profile are removed; other settings are retained.
2. Keep or disable **Display** according to the OLEDs on your halves. **Automatic sleep on the halves** and **Half sleep timeout (minutes)** control the halves. The receiver has no OLED/local encoder and stays awake by default; its optional sleep control is separate under **Dongle options**. Bluetooth profiles reserve two additional connection/pairing slots for the peripherals.
3. Choose **Save and build**. Current ZMK dongle profiles produce three device firmwares and two controller-specific reset files. The wizard selects the matching reset; do not send every file to every device. Roles and receiver-specific settings are managed by the profile; contradictory target flags are rejected before saving/building. The Studio USB preset applies to the dongle.
4. Open **Flash firmware** and select the setup **currently installed**, or **I’m not sure**. A topology change displays the pairing-reset notice. For each device, enter its bootloader once using your working combo or physical RESET, then connect only that controller by USB. Keep the other devices powered off during the transfer. Review and choose **Flash reset**. The app waits for USB removal and automatic bootloader return, records that transition and pauses. Review the matching final image and choose **Flash final firmware**. A successful host transfer returns to selection. If its final write is uncertain, acknowledge the observed restart instead. Repeat for the dongle and each half.
5. Disconnect or turn off each completed controller before proceeding to the next. After all matching firmwares are installed, connect the receiver by USB, power both halves, and test switches and encoders. The UF2 volume does not identify the half: select the actual connected device.

The nice!nano reset file is shared by compatible nice!nano/SuperMini controllers only. A XIAO needs its own reset file, even though both controllers use the nRF52840 UF2 family. Reset/firmware progress is tracked separately in the wizard. Each image requires its own review and explicit send. Completion uses a successful host transfer or your acknowledgement of an uncertain final write.

Reset firmware requests the bootloader only after a successful erase; a failed erase stays in reset firmware. The app observes USB removal and return before continuing. An unchanged volume, ambiguous devices, changed mount path or a 45-second timeout stops automatic continuation. Check the controller and use the guide to resume. Reconnection is evidence of a restart, not independent verification of erased settings. Final firmware write warnings still require your acknowledgement. See [UF2 transfer warnings](./firmware#restart-and-final-write-warnings).

## Rotate a half’s OLED 180°

Open **Settings → System layout and features → OLED orientation**. This control is shared by the Sofle profiles, with or without a dongle; see [OLED orientation](./configuration#oled-orientation). Enable **Rotate Right OLED 180°** to turn the right display toward you. Left and right can be selected independently; both start disabled. **OLED status display** must be enabled to change these controls.

Save, rebuild and flash the selected half. Changing orientation alone does **not** require clearing pairing or flashing the dongle. The setting is saved with the project and exported build configuration, and works with synchronization on or off. It preserves the horizontal status layout, colors, font sizes and displayed information. The current ZMK profiles also offer an experimental [vertical 32×128 layout](./configuration#vertical-oled-experimental), with name/number selection and overflow-only looping text.

The Sofle SSD1306 overlay reverses both hardware scan directions on the selected target, using the display’s segment-remap and COM-direction properties. See the [pinned Zephyr SSD1306 binding](https://github.com/zephyrproject-rtos/zephyr/blob/v4.1.0/dts/bindings/display/solomon,ssd1306fb.yaml). The 180° checkbox uses hardware scan directions; the optional vertical layout additionally rotates pixels in software.

## Optional layer and connection synchronization

In **Settings → Keyboard and firmware**, enable **Synchronize layer and connection with the halves**. It is **off by default**, saved in the project, and offered only by compatible hardware profiles. Changing it preserves the keymap. Selecting an unsupported profile turns it off. Imported/exported Z-MapFlow configuration preserves the setting.

- **Off:** no synchronization sender, receiver service or screen is compiled. The halves retain their normal local status display.
- **On:** the dongle sends the active layer index/name, selected Bluetooth profile and **actual selected output**, including ZMK's USB/BLE fallback. USB power alone is not treated as an active USB output.
- With **Display** enabled and the **horizontal layout** selected, each half follows ZMK's built-in status-screen appearance: connection at the top left, local battery at the top right and the active layer with a keyboard symbol below. It inherits ZMK's monochrome theme and display inversion, with the standard Montserrat 16 status font and Montserrat 12 layer font by default. USB output uses the USB symbol; Bluetooth uses the profile number with connected, disconnected or unpaired symbols. The battery shows a charging symbol when the half has USB power. A layer without a name shows its index; longer names scroll within the display width. Names remain bounded to 14 UTF-8 bytes and glyph support depends on the selected firmware fonts.
- With Display disabled, synchronization remains usable but no OLED screen is compiled.

After changing the option, **save, rebuild and flash the dongle and both halves**. The firmware carries out synchronization independently of the desktop app; Z-MapFlow does not need to remain open. All three operational devices must run matching firmware. The setting is compiled into firmware rather than changed live through USB. Ordinary keymap edits can still normally be flashed to the dongle only once the three devices share the same synchronization setting.

State is sent on changes, after connection/encryption/discovery and in a small 20-byte heartbeat every five seconds. No keycodes, WPM or continuous typing stream is transmitted by this module. It uses the existing paired, encrypted split BLE links without adding another pairing. Unchanged heartbeats do not redraw the OLED. Normal display idle/sleep behavior is retained; heartbeats do not count as key activity.

The receiver clears the displayed state on a recognized disconnection or after 15 seconds without a valid snapshot. `Waiting for dongle` and a disconnected symbol indicate unavailable state; reconnecting requests an initial snapshot even if the layer has not changed. This avoids treating a cached layer or connection as current. Initial reset, flashing, connection of both halves and typing have been tested by the author on three compatible nRF52840 controllers. Extended reconnection/sleep testing and the updated screen appearance still need physical validation.

Updating only this screen's appearance requires rebuilding and flashing both halves, without another pairing reset or a dongle update. Changing the synchronization option itself still requires matching firmware on all three devices.

While synchronization is enabled, **Display** and the synchronization option also manage screen selection and built-in widget flags in generated firmware. Legacy flags retained in an imported JSON/`.conf` are normalized during generation, without deleting the original advanced settings. Conflicting per-target overrides are rejected before building; the same screen selection applies to exported sources.

The synchronized screen reserves an 8192-byte LVGL heap on the halves. The 2048-byte default inherited by a custom screen is insufficient for initialization; explicitly smaller heaps are rejected by the module build. This changes display memory only, not the pairing protocol or bootloader.

The switch owns `CONFIG_ZMAPFLOW_STATUS_SYNC`; edit it through this control rather than contradictory `.conf` or per-target overrides. Initial topology migration still uses the pairing-reset workflow above. If previously paired firmware cannot reconnect after all three devices are updated, use the documented reset/reflash procedure.

## Required migration steps and resuming

The app tracks flash workflow locally per keyboard plugin, separately from the saved layout and compiled builds. Switching profiles or importing a JSON does not claim that a device was flashed. The first-use question is necessary because a UF2 volume does not report the installed split roles. Choose the actual installed setup; choosing **I’m not sure** requires a full cleanup.

When the central changes, cleanup and final installation run as one process per device. The backend requires that device’s reset acknowledgement or explicit cleanup skip before its final firmware; it retains completed devices when the next device is reset. Retired controllers receive cleanup only. Reset clears Bluetooth bonds and stored ZMK/Studio settings, preserving the bootloader and saved project.

Closing/reopening retains per-device cleanup, explicit skips, firmware progress and pending transfer receipts. A cleaned device resumes at final firmware without repeating cleanup. Rebuilding the same topology retains cleanup and clears final-firmware progress for the new build. Existing builds without the automatic-return capability retain the older two-stage guide; rebuild to use the combined flow. The reset and final image each require an explicit click. Automatic bootloader return is recorded separately from a manual acknowledgement. Successful transfers or restart acknowledgements record completion. Markers never block repeating a device; the header reset clears guide progress only.

After a manual/external flash, changing controllers, or switching to another physical keyboard of the same model, use **I flashed outside the app or changed controllers** to invalidate the recorded setup and start guided cleanup. The app cannot observe work done outside it. Local workflow state is not exported inside project JSON.

Each device card offers **Skip cleanup for this device** during a migration. Read the warning and choose **I understand, skip cleanup** to record **Cleanup skipped**, separately from a reset. Skipping on an active device can prevent the dongle and halves from connecting; if needed, clean and reinstall all affected controllers. A retired skipped device must stay off and disconnected until cleaned before reuse. Only destination devices receive final firmware. Cleanup choices persist for this migration and do not carry into a later topology change.

## Daily use and reverting

For ordinary keymap updates, choose **Update firmware**, leaving pairing intact. Bindings, layers and most behaviors run on the central, so after initial setup you can usually flash only the receiver and close the wizard. Changes to peripheral hardware, power, encoders or firmware compatibility require updating the affected halves too. The app continues to build all declared targets.

The two peripheral halves cannot type directly into a computer without the dongle. To return to the usual setup, select the original nice!nano/SuperMini profile, follow the mandatory cleanup of the dongle and both halves, then flash the normal left/right firmware. After resetting the retired dongle, disconnect it; it receives no normal half firmware. The current half-central profile builds reset files for nice!nano and XIAO, including cleanup of a retired XIAO dongle. The legacy ZMK 0.3 profile builds only the nice!nano reset; return from a XIAO dongle through the current half-central profile before selecting legacy firmware. The original profile remains the default; choosing the dongle is explicit. When Studio USB was enabled through the preset, switching back moves that preset to the left central again. Re-pair any host Bluetooth connection as needed.

## Reconnecting after sleep

Deep sleep disconnects a half's Bluetooth radio; after a key wakes it, allow a few seconds for reconnection. The USB-powered dongle should not need a manual restart. **Waiting for dongle** means the display has no fresh central state; check whether keys also stop working before treating it as a lost link.

The dongle profiles include scan recovery for the pinned ZMK revision. A failed scan start is retried after 500 ms, and a failed scan stop releases the reserved peripheral slot so the same half can try again. This does not clear pairing, restart the receiver, change the sleep timeout or change radio intervals. The repair is compiled independently of optional OLED synchronization, into the dongle only. The dependency checkout is left untouched; an unsupported source revision stops the build for review.

To test this repair on an existing setup, reopen the updated app, rebuild and flash **only the dongle**. Keep the matching half firmware and pairing settings. Let both halves sleep, wake each and test typing; repeat with USB/Bluetooth output and an unconnected host profile if applicable. Physical validation of this recovery is pending. If it still fails, use [USB logging](./diagnostics) on the dongle and capture the failure before restarting it. Repeated pairing resets are not a remedy for every connection failure.

See ZMK's [low power states](https://zmk.dev/docs/features/low-power-states) for the difference between idle and deep sleep.

## Technical references

The hardware files live in `internal/devices/soflev2/dongle/`. The receiver uses mock scanning and the exact Sofle transform/physical layout from the pinned ZMK revision, with two disabled local sensor placeholders preserving peripheral sensor indices. Each half enables only its own upstream encoder. Hardware roles, reset behavior and target-specific flags come from the plugin rather than keyboard-specific conditions in the editor/build core.

See the [official ZMK dongle guide](https://zmk.dev/docs/hardware-integration/dongle) and [split keyboard roles](https://zmk.dev/docs/features/split-keyboards). New keyboard/controller combinations need verified plugin profiles.

The optional module is included in exported sources under `zmapflow-status/` with `zephyr/module.yml`; no additional west dependency or ZMK fork is needed. Its sources and host protocol/transport simulations live in `internal/zmkmodules/statussync`. It uses a versioned encrypted GATT characteristic, a dedicated sender work queue, discovery/write retries and a coherent receiver cache. This is an experimental extension to the pinned ZMK revision, not an upstream ZMK feature.
