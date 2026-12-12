# ZMK configuration and languages

Settings are organized into **Keyboard and firmware**, **Application** and **Diagnostics** tabs. Application preferences are local; firmware options belong to the project. For USB logging and live serial capture, see [diagnostics](./diagnostics).

## Import a configuration

Select the correct keyboard/variant, then open its `.keymap`. The app also looks for the matching `.conf`, local `.h` headers and a nearby `build.yaml`. Geometry and physical binding order come from the selected plugin. Import does not modify your original repository.

Layers, macros, behaviors, combos and encoders are loaded. Omitted encoder rotations preserve inheritance. Import does not automatically add support for an unknown keyboard: see [keyboard plugins](../plugins).

Local `.dtsi` includes, conditionals and function-like defines in the keymap require prior expansion. Import is not a general-purpose preprocessor for every ZMK repository. Advanced properties and child nodes without dedicated controls are preserved and remain subject to compiler validation.

Exported `.keymap` bundles include the generated `.conf`, `build.yaml`, headers and plugin support files (including OLED snippets and custom screen sources). Keep those companion files together when using the configuration outside the app. Export does not replace an existing West manifest; external repositories still need the plugin dependencies and pinned ZMK revision.

## Flags and transports

**Settings → Application → Firmware compiler** selects Docker (default) or **Integrated (experimental)** for this computer. The integrated compiler is available in the app for supported Linux/Windows nRF52840 profiles and remains experimental. The app downloads and verifies its private tools after first-download consent; no Docker or prepared package folder is needed for this method. See the [environment experiment](../native-environments) for setup, storage controls and current limits. This preference does not change exported keyboard JSON. ZMK Studio/nanopb and external-module builds still require Docker with these initial packages.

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
