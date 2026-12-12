# Managed native environment prototype

The [native compiler experiment](native-build-prototype.md) is available as an optional **Integrated (experimental)** method in the desktop app. Docker remains the recommended default for broader compatibility. Published, pinned compiler packages download automatically; physical validation remains separate.

## Desktop experiment

Open **Settings → Application → Firmware compiler** and select **Integrated (experimental)**. This computer-local preference in `compilation.json` is separate from keyboard JSON exports. Unsaved firmware edits are not persisted when selecting a compiler. If reopening restores an incompatible project, the selector shows **Choose a compatible build method**, and the backend rejects native builds without silently falling back or rewriting the project. Linux/amd64 and Windows/amd64 packages cover the pinned current-ZMK nRF52840 profiles: Sofle v2 including its supported dongle controllers, Lily58 and wireless Silakka54. Sofle ZMK 0.3, wired RP2040/QMK, external plugin modules, ZMK Studio/nanopb builds (their additional protocol-generation tools are not packaged yet), macOS and other architectures are outside the current native package. There is no silent fallback to Docker. When Docker is missing or unreachable, its failed build has a structured availability code. The UI checks the current matching project before suggesting the integrated compiler and opens the Application settings on request; unrelated firmware failures do not receive this suggestion.

The app embeds an allowlist in `internal/compilation/packages.json`, including catalog SHA-256, platform, board list, ZMK revision and toolchain identity. Neither projects nor a downloaded checksum can replace those pins. An installed environment is reused offline. It does not automatically track new ZMK releases.

The panel separates installation status, download/disk sizes and actions. Version identifiers and extra explanations stay under **Compiler details**. The selected build method is the one used for subsequent builds.

**Published compiler packages download automatically.** Prepare the compiler in settings or start a compatible build, review the download size and approve the preparation. The app creates its private installation folder; users do not supply a prepared directory.

For unpublished maintainer prototypes only, choose **Install local packages** and select a prepared distribution directory matching its embedded pin. The app validates it through the same hash/inventory path as HTTPS, without starting a local server. Arbitrary catalogs, URLs, checksums and SDK paths are not exposed as product settings. The folder is needed for repair/reinstallation while packages remain unpublished; installed builds do not need it. Windows CI stages full experimental packages as a temporary artifact; their generated entry must be reviewed/pinned before manual use in a regular app build. CI's desktop API test explicitly injects that run's entry into its isolated test service, not into production preferences.

The backend creates and manages the installation directory; the selected local folder is only a source of tool archives for testing. Published entries hide the prototype folder-selection action and offer automatic download/installation instead.

For published entries, the first build asks before downloading and shows download and approximate installed sizes. Canceling that prompt happens before saving a new revision. Settings also offers an explicit preparation action. Preparation reports component bytes/stages and can be canceled; downloads resume on retry. Verification, repair, cache cleanup and removal share the operation guard with builds, flash and updates. Destructive storage actions require confirmation. Pending temporary-workspace cleanup remains visible.

Tools persist under the app data directory's `native-environments/`; caches are reported separately. Sizes describe logical file contents, not filesystem allocation. Clearing the cache keeps tools; removing an environment collects only unreferenced components. Projects, build snapshots and firmware history live outside that store and are preserved. Moving a portable store recreates compatible working paths; copying an executable alone does not copy its user-data environment, and uninstalling a package does not guarantee removal of user data.

Build history and the flash wizard identify Docker versus the integrated environment. Exact native component hashes remain in snapshot metadata and `native-environment.json`. Existing Docker fingerprints are preserved. Switching provider/catalog conservatively recommends updating all destination devices; key-only edits within one environment retain central-only advice. Compiler changes alone never trigger Bluetooth pairing resets: topology tracking remains independent. Old builds without environment metadata remain readable and are labeled Docker with an unavailable-details tooltip.

## Stage distribution assets without publishing

```sh
python3 scripts/native_distribution.py PREPARED_COMPONENTS NEW_OUTPUT_DIRECTORY \
  --tag native-env-2026-12-03
```

This verifies input hashes/sizes, stages flat platform-specific asset names, preserves provenance, and writes a catalog plus `registry-entry.json` with `published: false`. Component content identity is independent of its transport filename, so promoting identical archives does not duplicate tools. The metadata-only option is explicitly non-installable. The script and CI never create releases or upload release assets.

Before distribution, retain the exact staged bytes, review notices/licensing and provenance, review and embed its catalog pin, validate clean Windows/Linux installations and obtain hardware feedback. Producer archives are not promised byte-reproducible across runs; never silently replace bytes under an existing reviewed pin. Publish environments as a separate **prerelease**, so they do not become the latest app update. Mark an embedded entry published only after its assets are available and validated. Staging does not authorize publication.

### Prepare the automatic-download distribution

Use the **retained, reviewed** Linux and Windows distributions matching the embedded registry, rather than newly generated archives with different pins:

```sh
python3 scripts/native_notices.py REVIEWED_LINUX_DIRECTORY
python3 scripts/native_notices.py REVIEWED_WINDOWS_DIRECTORY
python3 scripts/native_release.py prepare \
  REVIEWED_LINUX_DIRECTORY REVIEWED_WINDOWS_DIRECTORY \
  --output NEW_RELEASE_CANDIDATE_DIRECTORY --commit FULL_REVIEWED_COMMIT_SHA
```

Notice collection reads the archives without modifying them and writes platform-specific third-party metadata and notice files. These inventories report shipped material; reviewing corresponding sources and redistribution requirements remains necessary before publication. Existing inventory outputs are preserved rather than silently replaced.

Conda file inventories can be larger than license texts. The collector accepts bounded metadata up to 16 MiB (including the approximately 2.6 MiB Git for Windows record) and fails explicitly on oversized selected inputs, rather than silently omitting a package. Blank license fields in a packed environment are not approval to redistribute it.

The revised notice scan also retains files inside license directories (including SPDX-named texts) and third-party notice filenames. The original Linux/Windows packages yielded 177/269 notice files respectively. The curated Windows base omits original-publisher payloads; their notices are retained when the desktop acquires those archives.

For maintainer review, collect the original package recipes and licenses from the exact explicit lockfiles:

```sh
python3 scripts/native_package_info.py \
  scripts/native-prototype/host-tools-linux-64.lock \
  scripts/native-prototype/host-tools-win-64.lock \
  --cache MAINTAINER_DOWNLOAD_CACHE --output NEW_PACKAGE_INFO_DIRECTORY
```

This maintainer-only tool needs libzstd to read `.conda` metadata. It verifies archive pins and copies bounded regular metadata/recipe/license files, without executing package scripts or installing tools. It does not approve redistribution. The original lockfile audit covers 78 unique packages. The curated Windows base omits producer-only 7-Zip and the original-publisher payloads listed in its schema-2 catalog. Corresponding-source attachments cover the rehosted GNU/LGPL runtime and SDK components; original licenses, recipes and patches remain available in the metadata archive.

Explicit review/source attachments named `native-third-party-*` can be passed through `prepare --supporting FILE...`. Their hashes and sizes become part of the release plan and activation checks; they do not change catalog pins or the app's compiler-download sizes. Keep `noticesAndSourcesApproved` false until the identified rights/source issues have been resolved.

Preparation checks the embedded entries, catalog pins, component hashes/sizes, platform coverage and toolchain provenance. It copies the exact assets into a separate candidate directory with checksums, a release plan and a review checklist. It does not change the app registry, create a tag or publish anything. The candidate should remain on a disk with room for approximately 1.4 GiB of compressed Linux/Windows packages.

After review, `native_release.py draft NEW_RELEASE_CANDIDATE_DIRECTORY` can explicitly upload a **private prerelease draft**. The command never publishes it, never marks it Latest, never clobbers assets and refuses an existing published or different release. Publication requires separate author instruction. Only listed package assets and review documents are uploaded.

After the reviewed prerelease has been published, record the completed notice/source review in the plan. `native_release.py activate NEW_RELEASE_CANDIDATE_DIRECTORY --output NEW_PROPOSED_REGISTRY.json` verifies the public prerelease identity, remote asset digests and anonymous HTTPS catalog downloads against the retained pins. It writes a **new proposed registry**, preserving the app source. Review that change separately before enabling downloads in an app build. A private draft cannot serve anonymous desktop installations.

## Package installation and reuse

`internal/nativeenv` installs the three existing component archives from a catalog whose SHA-256 must be supplied by a trusted caller. It checks catalog compatibility, descriptor hashes, provenance identity, archive hashes and declared sizes before publishing an environment. The desktop supplies embedded pins; standalone callers must establish their own trusted pin. A checksum from the same untrusted location does not establish authenticity. HTTPS is required. Literal loopback HTTP is an explicit developer-test option only, including on redirects.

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

Managed builds automatically recreate incomplete or wrong-location private runtimes on the next attempt. Only their working runtime and readiness marker are reset; installed components and build snapshots are preserved. The readiness marker is committed atomically after relocation succeeds. The legacy direct `--bundle` CLI retains its original strict cache checks.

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

Every managed build writes `native-environment.json` beside its snapshot/logs, identifying the catalog, platform, ZMK revision, toolchain identity and full component hashes. `native-workspace.json` records actual compiler inputs/cache and whether an alternate temporary workspace was needed. Effective target configurations are preserved under `native-configs/`, including before temporary workspace cleanup. Desktop results also record this provenance in their environment field and include the managed catalog in flash fingerprints, while preserving legacy Docker hashes.

## Installed and portable use

The desktop uses its per-user application data directory. Standalone callers select the store location and can keep an OS-specific store beside a portable executable. Moving the store on the same supported OS/architecture retains immutable components and selects a new workspace for runtime relocation. No tools need to be downloaded again. Old workspace copies can be cleared with `ClearCache`.

The managed provider accepts storage/project paths with spaces, Unicode and punctuation. Compatible paths retain their persistent cache. Other paths automatically use a private, physically compatible temporary workspace: SDK/sources are materialized as hardlinks where safe, with copies as a fallback across filesystems. Git metadata and Windows read-only files are copied to protect the installed originals. The runtime template is always copied before relocation. No symlink aliases, drive mappings, administrator requests or global tool installation are used to hide an incompatible physical path.

Temporary candidates are checked after resolving existing aliases. A user temp directory with an incompatible name is skipped in favor of standard OS temporary locations. Windows directories receive an explicit inherited user/SYSTEM DACL; POSIX directories use mode 0700. If no compatible writable location exists, the build reports that error. These temporary views can require additional setup time and disk space, especially when copying between filesystems; the previous compiler-throughput benchmark does not measure this fallback cost. Temp views are removed after success/cancellation, while installed packages remain in their original location.

Owner-bound journals and separate OS leases protect external workspaces. After a launcher crash, the next store operation reclaims unused owned workspaces. Cleanup never recursively adopts unmarked/mismatched contents or deletes another active portable copy's workspace. Unresolved journals remain visible as `pendingWorkspaces` and are preserved by cache cleanup for safe recovery. Linux packages still require filesystem support for their links; arbitrary USB filesystems and clean end-user Windows installations are not yet claimed.

## Validation

The Go tests cover offline reuse, component sharing across versions, failed-upgrade preservation, hash corruption/targeted repair, resumed/cancelled downloads, metadata/board/platform rejection, unsafe archives, cache cleanup, portable moves, cross-process leases and crash cleanup. The Windows workflow runs native manager tests, assembles/downloads real Windows components and compiles using private developer tools.

Desktop coverage adds local preference persistence, unsupported profiles, unpublished package restrictions, prepared-folder install/repair/removal, cancellation before saving a revision, environment provenance, legacy history compatibility and advice after compiler changes. UI tests cover byte progress, cancellation, confirmation, partial-install cleanup and native dialog language ordering. A real Linux desktop API test installed a prepared folder and generated two Lily58 UF2s: 215.82 s compilation, 302.04 s including the local install. This does not measure an Internet download. Chromium checks in English/Portuguese at 1440/900px found no horizontal overflow. Windows desktop API and full app CI are retained on the draft PR; hardware and clean end-user machines remain separate tests.

`TestDesktopIntegratedDownloadBuild` exercises a fresh installation through the real desktop build API: a local HTTPS fixture serves the exact component bytes, the first-build consent is accepted, three archives are downloaded once, and two valid Lily58 UF2s are generated. After stopping the server, a reopened app service reuses the environment without a local-package directory. The Linux run took 326.14 s including transfer, extraction and compilation; local HTTPS throughput is not an Internet-download benchmark. Windows CI exercises this same automatic-download path with its own produced packages in an isolated service. Published entries are enabled only after the separate distribution review and activation checks.

Distribution tests cover corrupt/changed assets, provenance mismatch, incomplete platform/asset lists, unsafe notice inputs, preservation of existing outputs, draft-only uploads, remote-release mismatches and anonymous catalog verification. They use synthetic archives and mocked release APIs; ordinary tests never upload or publish anything.

After publication and registry activation, the manually dispatched **Published native compiler download** workflow tests a fresh Linux and Windows host against the real embedded URLs/pins. `TestDesktopIntegratedPublicDownloadBuild` refuses unpublished entries and local package overrides. It downloads/prepares tools, compiles Lily58, reopens the service and compiles again with the environment HTTP client rejecting downloads, comparing both UF2s. The local HTTPS integration test exercises the same rebuild path before publication. This workflow tests the headless desktop API, not the graphical first-download prompt or physical hardware; ordinary CI keeps these large downloads opt-in.

The registered **Native firmware prototype** workflow can also invoke that smoke from the PR branch with dispatch inputs `native: false` and `public_download: true`, before the new workflow is available on the default branch. This download-only dispatch skips duplicate app checks; the normal PR CI still validates the exact app commit. Run it only after the embedded entries are enabled and their public source URLs are verified. The local HTTPS installation/reopen/recompile run passed in 364.14 s total (227.55 s for first installation/build); both offline UF2s matched their first build.

For a real package lifecycle test:

```sh
python3 scripts/native_environment_smoke.py \
  --components build/native-prototype/stage2/components \
  --manager /path/to/native-env-prototype \
  --probe /path/to/native-build-prototype \
  --work /path/without-spaces/fresh-smoke-directory
```

It installs from a loopback server, stops that server, verifies the installation, interrupts the first runtime preparation and retries without manual cleanup. It then compiles five Sofle dongle/relay/portrait/reset targets offline, moves the environment to a path containing spaces/Unicode/semicolon, sets an incompatible user temp directory, compiles two Lily58 targets offline using automatically selected paths, checks temporary cleanup and verifies the installed originals. Finally it clears caches and confirms all three installed components can be reused offline. Each archive must have been requested exactly once. Logs, build provenance, UF2s, effective configs and a report remain in the experiment directory.

The first Linux run completed five Sofle targets in 260.57 s and two Lily58 targets after moving the store in 169.94 s. The five Sofle UF2s match the prior native/Docker artifacts byte-for-byte. [The Windows lifecycle run](https://github.com/Henriquex25/Z-MapFlow/actions/runs/46819778092) also passed both offline builds, the portable move and cleanup. Its five Sofle UF2s match Linux/Docker; the saved effective configs confirm dongle sleep off/reconnection repair on and peripheral sleep/portrait synchronization on. On both platforms, all three archives were requested once; cache cleanup left three installed components and zero temporary/workspace bytes. These are functional tests, not a new controlled benchmark. Physical testing and production distribution remain separate.

## Application and compiler distribution

`0.5.0-beta.1` and `0.5.0-beta.2` tested the Linux/Windows application and its pinned compiler packages. The `0.5.0` application release retains the same automatic preparation. Compiler-only `native-env-*` prereleases remain separate, public dependency archives; users install only Z-MapFlow. Keeping tool archives separate avoids bundling hundreds of MiB in every application download and allows each host to fetch only the packages matching its platform. The pinned catalog prevents an unreviewed package or new ZMK revision from being installed automatically. Stable update checks ignore prereleases of the application; this does not block the stable app from downloading its pinned compiler dependencies.

Windows catalog schema 2 retains three installed components and adds pinned original-publisher archives to the runtime. The desktop obtains Git, the Microsoft C/C++ runtime packages and DTC directly from their original distribution URLs, verifies each complete archive, and assembles the private runtime without running package installation scripts. The rehosted base omits those payloads and the producer-only 7-Zip executable. The original publishers' notices are retained in the installed runtime. Total download/installed sizes include these additional archives. Complete assembled tools survive cache cleanup and support offline rebuilds; failed assembly never publishes a usable profile. Legacy schema 1 remains readable for previously installed prototype environments.

The component identity covers every upstream archive digest, format, destination and declared size. Transport URLs can change without changing identical installed content. ZIP paths, conda package streams, compressed/decompressed sizes, duplicates and links are bounded and checked before atomic installation. Maintainer fixtures exercise corruption/repair and offline reuse; native Windows CI verifies the real assembled runtime and firmware output.

## Windows profile paths and preparation progress (beta.2)

A standard Windows profile exposed a generated Nordic Bluetooth dependency path of exactly 260 characters, although the runtime-cache root passed the previous ASCII/100-character check. Build-output roots now have a separate 72-character budget, reserving room for target/object names. When needed, an owner-bound private temporary directory holds only generated outputs. Compatible SDK/source paths and the relocated runtime cache remain persistent. `native-workspace.json` records the separate `build` root. Existing lease, cleanup and crash-recovery ownership checks cover these outputs too; existing compiler packages are reused.

Preparation reports actual bytes during archive verification and extraction, with throttled updates and a final completed sample. Unknown-length stages use an explicit animated indicator, including in Windows WebView2, with reduced-motion support. Cancellation during extraction preserves a completed downloaded archive for retry without transferring it again.

The public Windows desktop smoke uses an isolated profile-length root reproducing the reported 98-character runtime-cache path. It compiles through the shipped catalog, reopens the service with downloads blocked, checks identical UF2s and confirms that the private runtime was not prepared again. This regression does not change the host's long-path registry policy or touch personal app data.
