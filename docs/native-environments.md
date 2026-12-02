# Managed native environment prototype

This is the backend/CLI phase of the [native compiler experiment](native-build-prototype.md). Docker remains the desktop default. No GUI preference, first-launch download flow, public package hosting, release or hardware flash is added here.

## Package installation and reuse

`internal/nativeenv` installs the three existing component archives from a catalog whose SHA-256 must be supplied by a trusted caller. It checks catalog compatibility, descriptor hashes, provenance identity, archive hashes and declared sizes before publishing an environment. Production integration must provide embedded pins or an authenticated signed catalog; downloading a checksum from the same untrusted location would not establish authenticity. HTTPS is required. Literal loopback HTTP is an explicit developer-test option only, including on redirects.

An interrupted download retains a partial archive and can resume with HTTP Range. A server that ignores Range restarts the download rather than appending a duplicate full response. Failed/incomplete installs never publish a profile. Successfully installed components are retained and shared by content ID across profiles; a failed upgrade leaves an existing working profile intact. Completed compressed archives are deleted after extraction. There is no automatic adoption of a new ZMK version.

Archive extraction uses Go's bounded `os.Root`, rejects traversal, writes through symlinks, cross-component links, duplicate paths, special files and excess declared size. It preserves required internal symlinks/hardlinks and executable modes. Each component has a file inventory for explicit full verification and repair. Ordinary reuse checks installation records/descriptors without hashing gigabytes of unchanged files on every build. `repair` performs the full check and downloads only missing/damaged components; affected runtime caches are invalidated.

## Lifecycle API

- `Install`: install/reuse a pinned compatible profile, or explicitly repair it.
- `Acquire`: retain an exclusive cross-process lease throughout compilation. Installation, cleanup and removal return a busy error while the store is in use.
- `Inspect`: profiles, unique components/references, declared logical unpacked sizes and temporary/workspace byte counts. Profile totals overlap when components are shared; aggregate the unique component list for a store total. Completed unreferenced components from an interrupted install remain visible.
- `Verify`: compare installed files, executable bits and links against the component inventory.
- `ClearCache`: remove runtime copies, compiler outputs, incomplete downloads and staging files, preserving installed components/profiles. The next build recreates its runtime without downloading tools again.
- `Remove`: remove a selected profile/workspace and collect components unused by any remaining profile.
- `PruneUnused`: collect unreferenced components without removing installed profiles. Corrupt profile metadata blocks collection until its references can be resolved by repair/removal.

OS file locks release after process exit. On POSIX, compiler supervisors inherit the lease descriptor so a launcher crash cannot release the store while its compiler is still running. Windows uses file locking and the native provider's kill-on-close Job Object. These are lifecycle safeguards, not a security sandbox.

If the first private-runtime preparation is interrupted, use `clear-cache` before retrying the build. This removes its incomplete working copy and preserves the downloaded components, so recovery does not need another tool download. Automatic recovery of that compiler-specific working-copy state remains a desktop-integration task.

The store must be a dedicated empty directory or one already carrying the manager's ownership/schema marker. Cleanup never adopts an unrelated nonempty directory or touches desktop projects, backups or build snapshots outside the store. The API uses short content addresses and relative profile records; no global tools or shell settings are installed.

## Developer commands

Build the two standalone CLIs on the consumer's OS:

```sh
CGO_ENABLED=0 go build -o native-env-prototype ./cmd/native-env-prototype
CGO_ENABLED=0 go build -o native-build-prototype ./cmd/native-build-prototype
```

For a maintainer-owned local test catalog, serve the prepared component directory from the previous phase:

```sh
python3 -m http.server 8788 --bind 127.0.0.1 \
  --directory build/native-prototype/stage2/components
```

Obtain the trusted SHA-256 from the local `catalog.json` (for example with `sha256sum`) and substitute it below. Remote consumer pins must come from an authenticated application catalog/release, not be trusted merely because a remote server supplied them.

```sh
./native-env-prototype install --root /path/without-spaces/environments \
  --catalog-url http://127.0.0.1:8788/catalog.json \
  --catalog-sha256 TRUSTED_CATALOG_SHA256 --allow-loopback-http

./native-build-prototype --environment /path/without-spaces/environments \
  --catalog-url http://127.0.0.1:8788/catalog.json \
  --catalog-sha256 TRUSTED_CATALOG_SHA256 --allow-loopback-http \
  --work '/path/to/consumer João' --variant nice_nano_v2_dongle --status-sync
```

After installation, stop the server: both repeated `install` and compilation use the installed catalog/components without contacting it. The build provider checks the selected plugin's revision/boards before downloading tools. Unsupported external module arguments are rejected before installation. The compiler reads shared components directly; no duplicate toolchain/source bundle is created for each keyboard.

```sh
./native-env-prototype list --root /path/without-spaces/environments
./native-env-prototype verify --root /path/without-spaces/environments --id CATALOG_SHA256
./native-env-prototype repair --root /path/without-spaces/environments \
  --catalog-url https://trusted-host.example/catalog.json --catalog-sha256 CATALOG_SHA256
./native-env-prototype clear-cache --root /path/without-spaces/environments
./native-env-prototype prune --root /path/without-spaces/environments
./native-env-prototype remove --root /path/without-spaces/environments --id CATALOG_SHA256
```

Every managed build writes `native-environment.json` beside its snapshot/logs, identifying the catalog, platform, ZMK revision, toolchain identity and full component hashes. Desktop histories/flash fingerprints still use the existing Docker identity; migrating them is required before exposing a native provider preference in the GUI.

## Installed and portable use

The caller selects the store location. A future installed application can choose its per-user data directory; a portable edition can keep an OS-specific store beside its executable. Moving the store on the same supported OS/architecture retains immutable components and selects a new workspace for runtime relocation. No tools need to be downloaded again. Old workspace copies can be cleared with `ClearCache`.

The manager itself installs/maintains stores in paths with spaces and Unicode (tested). The pinned compiler still requires a store path without whitespace/semicolons; the managed provider rejects incompatible paths before a large download. Automatic compatible path selection and broader portable filesystem tests remain pending. Linux packages also require filesystem support for their links. This phase does not claim arbitrary USB filesystem or clean end-user Windows installation support.

## Validation

The Go tests cover offline reuse, component sharing across versions, failed-upgrade preservation, hash corruption/targeted repair, resumed/cancelled downloads, metadata/board/platform rejection, unsafe archives, cache cleanup, portable moves, cross-process leases and crash cleanup. The Windows workflow runs native manager tests, assembles/downloads real Windows components and compiles using private developer tools.

For a real package lifecycle test:

```sh
python3 scripts/native_environment_smoke.py \
  --components build/native-prototype/stage2/components \
  --manager /path/to/native-env-prototype \
  --probe /path/to/native-build-prototype \
  --work /path/without-spaces/fresh-smoke-directory
```

It installs from a loopback server, stops that server, verifies the installation, compiles five Sofle dongle/relay/portrait/reset targets offline, moves the environment, compiles two Lily58 targets offline, clears caches and confirms all three installed components can be reused offline. Each archive must have been requested exactly once. Logs, build provenance, UF2s, effective configs and a report remain in the experiment directory.

The first Linux run completed five Sofle targets in 260.57 s and two Lily58 targets after moving the store in 169.94 s. The five Sofle UF2s match the prior native/Docker artifacts byte-for-byte. [The Windows lifecycle run](https://github.com/Henriquex25/Z-MapFlow/actions/runs/46819778092) also passed both offline builds, the portable move and cleanup. Its five Sofle UF2s match Linux/Docker; the saved effective configs confirm dongle sleep off/reconnection repair on and peripheral sleep/portrait synchronization on. On both platforms, all three archives were requested once; cache cleanup left three installed components and zero temporary/workspace bytes. These are functional tests, not a new controlled benchmark. Physical testing and production distribution remain separate.
