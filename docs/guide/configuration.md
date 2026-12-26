# ZMK configuration and languages

Settings are organized into **Keyboard and firmware**, **Application** and **Diagnostics** tabs. Application preferences are local; firmware options belong to the project. For USB logging and live serial capture, see [diagnostics](./diagnostics).

## Import a configuration

Select the correct keyboard/variant, then open its `.keymap`. The app also looks for the matching `.conf`, local `.h` headers and a nearby `build.yaml`. Geometry and physical binding order come from the selected plugin. Import does not modify your original repository.

Layers, macros, behaviors, combos and encoders are loaded. Omitted encoder rotations preserve inheritance. Import does not automatically add support for an unknown keyboard: see [keyboard plugins](../plugins).

Local `.dtsi` includes, conditionals and function-like defines in the keymap require prior expansion. Import is not a general-purpose preprocessor for every ZMK repository. Advanced properties and child nodes without dedicated controls are preserved and remain subject to compiler validation.

Exported `.keymap` bundles include the generated `.conf`, `build.yaml`, headers and plugin support files (including OLED snippets and custom screen sources). Keep those companion files together when using the configuration outside the app. Export does not replace an existing West manifest; external repositories still need the plugin dependencies and pinned ZMK revision.

## Flags and transports

**Settings → Application → Firmware compiler** selects Docker (default) or **Integrated (experimental)** for this computer. The integrated compiler is available in the app for supported Linux/Windows nRF52840 profiles and remains experimental. The app downloads and verifies its private tools after first-download consent; no Docker or prepared package folder is needed for this method. See the [environment experiment](../native-environments) for setup, storage controls and current limits. This preference does not change the project firmware options; complete export includes it as an application preference. ZMK Studio/nanopb and external-module builds still require Docker with these initial packages.

The compiler panel groups download/disk sizes and actions; technical identifiers are under **Compiler details**. Manual local-package selection is reserved for unpublished maintainer prototypes; the app manages its installation directory and downloads.

Compiler preparation shows byte progress during download, verification and extraction. Other preparation stages show an activity indicator. On Windows, generated build files automatically use a short temporary path when necessary, while compatible installed tools and the runtime cache are reused.

The build method is saved separately from the keyboard project. Save firmware-flag changes before closing the app. If the restored project is incompatible with the saved integrated preference, the selector asks for a compatible method; compilation stays blocked until the configuration is compatible or you choose Docker.

In **Settings**, configure available options and additional Kconfig flags such as `CONFIG_ZMK_STUDIO=y`. The Studio USB preset applies the required flags and snippet to the central target. Confirm controller compatibility.

Snippets and CMake arguments belong to individual build targets. USB typing and Studio’s USB transport are separate features; select the options supported by your revision and hardware. See the [official ZMK documentation](https://zmk.dev/docs) for their dependencies.

## Choose the keyboard language

Open the **Languages** tab in the action palette and use its **Keyboard language** selector. The selector is shown only on that tab. Choose **US / ANSI** or **Portuguese (Brazil) — ABNT2**, or a previously imported header. The same selection is available in **Settings → Operating system layout**.

For ABNT2, select Portuguese and the palette opens **Languages** with its included characters, such as `Ç`. Drag a character onto a key, or click it and then click its destination. You can search by character or alias. Existing assignments keep their codes when you choose another language.

### Add another language

1. Open **Languages → Find languages**. This opens the [ZMK Locale Generator headers](https://github.com/joelspadin/zmk-locale-generator/releases/latest) in your browser. Download the `.h` matching the keyboard layout configured on your computer.
2. Choose **Add language (.h)** in the palette and select that file. Keep any local header dependencies beside it when importing.
3. The app selects the imported header and shows its aliases. Drag them onto your keyboard. If a header explicitly annotates a character, the app can display that symbol; otherwise it shows the alias name.

The app retains the imported files and include statements in the project, keymap export and firmware build. **Settings → Headers and languages** lets you create or edit a header as an advanced option. Import refuses conflicting files with different contents.

Configure the same keyboard layout in your operating system. The app does not switch the OS layout: [ZMK sends key codes interpreted by the host](https://zmk.dev/blog/2024/01/05/zmk-tools#zmk-locale-generator).

**Interface language is separate:** English or Brazilian Portuguese under **Settings → Application** changes app controls only. It does not enable ABNT2, change your firmware or translate user-created layer/macro names.

## OLED orientation

For Sofle v2, open **Settings → System layout and features → OLED orientation** and enable **Rotate Right OLED 180°** to turn the right screen toward you. The left OLED can be rotated independently. Both options start disabled and are available on the current and ZMK 0.3 profiles, **with or without a USB central dongle**. Enable **OLED status display** to change orientation; disabling the display retains your choices.

Save, rebuild and flash the selected half. Changing orientation alone needs no pairing reset. The setting preserves the existing horizontal status layout, colors and font sizes; it does not add information to a screen that the selected profile does not normally provide.

Orientation is stored per build target in the project and exported `build.yaml`, and survives switching between supported Sofle profiles. Changing the central/controller can still require the [separate pairing-reset workflow](./dongle); orientation alone does not change that topology.

## Bluetooth and power

In **Settings → Bluetooth and power**, **Sleep timeout (minutes)** sets the inactivity period before automatic sleep. For example, `15` means 15 minutes and `1.5` means 90 seconds. The existing supported range remains one second to 24 hours; fractions of a minute are accepted.

The backend validates the value and converts it to milliseconds for the saved project and ZMK's `CONFIG_ZMK_IDLE_SLEEP_TIMEOUT`. Opening an existing project or importing a `.conf` preserves its exact millisecond value, including a value that is not a whole number of minutes. Enable **Automatic sleep** to use this timeout.

With a central dongle, these controls are labeled **Automatic sleep on the halves** and **Half sleep timeout (minutes)**. The receiver stays awake by default. Its independent, optional sleep setting is under [Dongle options](./dongle#native-dongle-options); enabling battery sleep on a receiver without a wake key can require a physical reset to use it again.

## Edit combos, macros and behaviors

Combos, macros, behaviors and conditional-layer rules start collapsed. Their name and header actions remain available. Use the arrow to expand one resource; other cards keep their state. Opening and closing is animated, with reduced-motion preferences respected and the header kept in place. An invalid unfinished field keeps its card open until corrected, so collapsing cannot hide a save error.

For a combo, expand its card and select at least two trigger positions in the keyboard preview. Under **Combo action**, choose a **Behavior**, then its parameters:

- **Key press (&kp):** click the key slot and choose from the palette, or enter a supported shortcut under **Advanced parameter**.
- **Macros / Behaviors:** choose a macro or custom behavior created in the project. Its invocation parameters appear when required.
- **Enter bootloader (&bootloader):** no parameter is needed, so no key field appears.

The behavior selector includes search: click it and type a name, code or group, such as `bootloader` or `Macros`. Use the arrow keys and Enter, or click a result. Escape cancels the search; typing a query alone does not change the binding. Long lists render only their visible options. The optional **Advanced parameter** field accepts validated shortcuts such as `LC(A)`.

Actions that are unavailable for the keyboard, invalid or recursive are disabled. You can still drag an action from the palette or use advanced ZMK code. Macro steps expose the action dropdown and parameter slots through the pencil icon; behavior child actions use the same controls, following their parameter limits. Combo layer checkboxes restrict activation; no layers selected means all layers.

For a dongle's bootloader, see [the combo shortcut](./dongle#enter-the-dongle-bootloader-with-a-combo).

Key and listed-parameter fields now use slots backed by the lower palette, filtered to the selected argument. Only the action-type selector remains a dropdown; advanced text entry is optional. See [choosing actions and parameters](./getting-started#choosing-actions-and-parameters).

## Vertical OLED (experimental)

![OLED layout and layer label settings](/images/z-mapflow-oled-settings.png)

![Portrait OLED with shorter text, compact USB layout and connected/disconnected peripherals](/images/z-mapflow-portrait-oled.png)

Emulated firmware, enlarged for readability; physical screen appearance still needs testing.

On the **current ZMK Sofle v2 profiles**, each half also has an **OLED layout** selector in **Settings → Keyboard and firmware → OLED orientation**. Choose **Vertical · 32×128** for the standard 0.91-inch 128×32 SSD1306. The ZMK 0.3 profile retains horizontal/180° support only; other keyboard plugins do not yet offer portrait mode.

The portrait screen keeps the monochrome theme and uses a nominal 14px size for every field. Text uses a narrow bitmap font derived from LVGL's UNSCII, with an 8px character advance; standard ZMK symbols come from Montserrat 14. BASE and 100% fill 32 pixels without scrolling. The order is always battery, percentage, connection/state, then layer. The slightly shorter text keeps its 8px advance and adds breathing room: gaps are 5px, or 2px in name-and-number mode so seven rows fit without clipping. Bluetooth uses two connection/profile rows, with X replacing the checkmark in the same row when disconnected. USB uses only one row and moves the layer up to avoid an empty space; battery and connection stay anchored. Choose **Layer name**, **Layer number**, or **Name, then number below** independently per half. Numbers use the app's zero-based layer indices. Scrolling is enabled only when text exceeds the available width and loops at the end; unchanged battery/status updates do not restart that scrolling. The default portrait direction was corrected after the Sofle hardware test. **Invert … vertical OLED** adds another 180° in portrait mode; horizontal mode retains the **Rotate … OLED 180°** label. The narrow font retains four characters per line. Icons retain their proportions, so different shapes can have different visible widths at the same nominal size.

With a central dongle, enable **Synchronize layer and connection with halves** to show the dongle's layer and output. Without the relay, a peripheral only shows its own battery and split-connection icons, without Connected/Waiting for central messages or the central's layer or host output. The central half can show its local layer/output normally. The relay keeps its existing bounded layer-name payload; this change does not expand it.

Save, rebuild and flash the changed half; the layout alone requires no pairing reset. If enabling synchronization for the first time, update the dongle and both halves as described in the [dongle guide](./dongle). Disabling Display preserves orientation/style for later use. Switching to a profile without portrait support removes its portrait settings.

This mode uses software pixel rotation and is **pending physical OLED testing**. Automated pixel tests, emulation and firmware builds cannot establish contrast, reading direction or real-device scrolling quality. Keep the horizontal layout available as a fallback.

## Transfer settings between computers

Use **Export** and **Import** in the right sidebar.

**Export** opens a dialog with two options:

- **Complete settings (.zip):** the keyboard project (layout, macros, combos, behaviors, firmware flags, central/dongle hardware variant, per-target settings and custom headers), interface language and compiler preference, including **Integrated**. The current valid edits are included even if they have not been saved.
- **ZMK keymap (.keymap):** keyboard layout and firmware configuration, with the required companion files, excluding application preferences. Standalone JSON export is no longer offered.

**Import** opens one file picker. A `.keymap` imports only the keyboard project, retaining application preferences and looking for companion files. A `.zip` is validated as a complete Z-MapFlow settings archive before confirmation and application. Keymap import always previews the keyboard, hardware variant and layer/resource counts, explaining that saving is required afterward. Until saving, **Discard changes** restores the project open before the first pending import, including pre-existing edits. A keyboard project imported from a complete ZIP is saved immediately; its confirmation explicitly explains this.

The ZIP contains only `manifest.json`, `project.json` and `preferences.json`. Build outputs, firmware binaries, logs, caches, downloaded tools, machine-specific paths, download permissions and records of previously flashed hardware are excluded. Community invitation activity and temporary editor state (selected tab, zoom, open cards) are also local. Transferring settings never compiles or flashes a device.

The import checks the plugin, plugin version, hardware variant, project references and generated source recipe before asking for confirmation. An unavailable plugin or incompatible project produces a warning: the whole keyboard project is skipped, the current keyboard project stays unchanged, and compatible application preferences can still be imported. Unsupported language/compiler preferences are skipped independently. A corrupt ZIP or unsupported archive format is rejected before applying changes. The confirmation lists any skipped parts; the final message repeats the warnings. A partial import does **not** make both keyboards' recipes identical.

A successful complete project import is saved immediately. Before replacement, the current project (including valid unsaved edits) and preferences are written to `settings/previous-settings.zip` inside the application data directory. Its location appears after import; import this ZIP to recover the previous settings. Only the latest recovery copy is retained.

Integrated compiler selection transfers without tools or permission to download them. Packages are resolved for the destination OS; the same-platform environment pin is retained. Unsupported environments remain explicitly unavailable rather than silently switching to Docker. The normal preparation/download flow still applies on a new computer.

Use compatible app/plugin versions on both computers. The archive checks that the project generates the same source recipe, including the ZMK revision and build image. It does not promise byte-identical firmware binaries across different operating systems or toolchains. To move later edits, export and import again: this is a manual transfer, without automatic merging or a synchronization server.

## Changes that have not been saved

A small amber dot appears next to the keyboard selector at the top while there are changes, a new unsaved layout, or pending invalid fields. Hover to read its tooltip; the indicator is also keyboard-focusable. There is no persistent banner or status text occupying the editor.

After keymap import, the tooltip explains that the layout has not been saved and points to **Save** in the sidebar. The dot clears after saving successfully or discarding changes. A failed save keeps the indicator and the option to recover the previous project. If that previous project already had unsaved edits, those edits remain pending after discarding the import.

## Clone macros, combos and behaviors

Each item's header has a **Clone** button, available while the card is collapsed. The copy appears immediately after the original, with a new ID and a distinct name (`(copy)`, `(copy 2)`, etc.). Timing, actions, parameters, trigger positions and layer references are preserved. Editing the copy does not modify the original or the saved snapshot; save the project to keep your copies.

Behavior definitions can be cloned independently. Global customizations such as `&sk` remain unique: their Clone button is disabled with an explanation. Create a new behavior definition for an independently assignable configuration. Native subnode labels and their internal references receive new identities in a cloned definition, preserving external references.

The **Export → ZMK keymap** action writes ZMK sources and companion files. For a single ZIP that also includes application preferences, use **Export → Complete settings (.zip)**. Exported keymaps preserve combo and conditional-layer names in an editor metadata comment without changing firmware sources. Keep this comment when editing externally. Legacy files without metadata reuse names from the locally saved project when IDs match. Names absent from both the file and the local project cannot be recovered automatically.
