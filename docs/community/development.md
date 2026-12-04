# Development

## Environment

Use Go as required by `go.mod`, Node 24/npm and Wails CLI matching the Go module (`v2.15.0` currently). Official Linux builds use GCC, GTK 3 and WebKitGTK 4.1.

```sh
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
go install github.com/wailsapp/wails/v2/cmd/wails@v2.15.0
npm ci --prefix frontend
python3 scripts/wails.py dev -tags webkit2_41
```

Docker is needed for firmware builds through the desktop app and the Docker integration test. If your existing environment uses WebKitGTK 4.0, omit `-tags webkit2_41` from Go/Wails commands.

## Checks

```sh
npm run format:check --prefix frontend
npm test --prefix frontend
npm run build --prefix frontend
go test -race -tags webkit2_41 ./...
go vet -tags webkit2_41 ./...
python3 -m unittest discover -s scripts -p 'test_*.py' -v
python3 scripts/wails.py build -tags webkit2_41
```

After changing Go models or exported API methods, regenerate the bridge:

```sh
python3 scripts/wails.py generate module -tags webkit2_41
```

Frontend data types derive from these models; do not maintain separate geometry types or edit generated bindings manually. Preserve immutable snapshots, stable IDs and plugin compatibility. Read `AGENT.md` before changing core behavior.

## Version

`VERSION` is the single version source. Go embeds it, and the CLI, header, updater and package scripts consume it. `scripts/wails.py` temporarily supplies this value to Wails native package metadata and restores the configuration afterwards. Do not add independent app versions to frontend manifests or linker flags.

## Interface translation

English strings are the canonical keys. The shared English/Brazilian Portuguese catalog is `internal/i18n/pt-BR.json`, used by React and native Go dialogs. Use `tr()` for app text and placeholders for dynamic values. Components subscribe with `useLocale()` so changes take effect without remounting the editor.

Application preferences are persisted independently of the firmware project. Never translate ZMK code, filenames, IDs or user-created names. Update the catalog and test both languages when changing visible controls.

## Documentation

```sh
npm ci --prefix docs
npm run dev --prefix docs
npm run build --prefix docs
```

The [VitePress](https://vitepress.dev/) site uses English at the root and Brazilian Portuguese under `/pt-BR/`, with local search. The Pages workflow publishes `main`; PRs validate the build. Keep corresponding pages up to date.

## Firmware integration

```sh
ZMAPFLOW_DOCKER_TEST=1 go test ./internal/firmware -run '^TestDockerIntegration$' -v -timeout 45m
```

This downloads dependencies and compiles firmware without flashing hardware. Automated copy tests must use simulated volumes.

An opt-in [portable native build experiment](../native-build-prototype) tests a prepared Linux toolchain without changing the desktop's Docker provider. It is developer work, not an available end-user build mode.

## Windows development and validation

Use Windows x64, Go from `go.mod`, Node 24, the matching Wails CLI, Microsoft WebView2 and NSIS on PATH. Build without Linux WebKit tags:

```powershell
npm ci --prefix frontend
npm run build --prefix frontend
go test ./...
go vet ./...
python scripts/wails.py build -platform windows/amd64 -webview2 embed -nsis -installscope user -skipbindings -m -nosyncgomod
python scripts/package_windows.py
```

The Windows CI job performs these checks and runs `python scripts/windows_install_smoke.py` on its clean runner account. That smoke test installs to a temporary directory with spaces, checks payload/version/notices, uninstalls and verifies configuration survives. Do not run it on an account with an existing installation. The updater test uses simulated parent/helper/app processes, never an actual keyboard.

Linux can cross-build the executable/NSIS installer with the same Wails command if NSIS is installed. Windows packaging runs a real executable version probe and must run on Windows. Cross-compilation alone does not validate WebView2, Docker Desktop or physical UF2 transfer.
