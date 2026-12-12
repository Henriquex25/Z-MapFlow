# Portable native build experiment

This developer experiment now includes an [optional integrated desktop compiler](native-environments.md). **Docker remains the default; the optional integrated compiler uses published pinned packages and remains experimental.** Producers target Linux and Windows x86-64, the current pinned ZMK revision and an nRF52840 toolchain shared by compatible keyboards. See the dated results below for what was actually executed. macOS is outside this phase.

The experiment asks whether a prepared package can compile firmware without Docker, a system Python/Git/compiler, network access during compilation, global package installation or changes to the user's shell configuration. It isolates dependencies and settings; it is **not a security sandbox**. The operating system's kernel, dynamic loader and compatible system libraries remain requirements.

## Build a package (maintainer machine)

Requires Python for the producer script, Go to build the test command, network access, disk space and Linux x86-64. These are producer requirements; the consumer uses the prepared package and compiled command.

```sh
python3 scripts/native_bundle_prototype.py --root build/native-prototype
CGO_ENABLED=0 go build -o build/native-prototype/native-build-prototype ./cmd/native-build-prototype
```

The producer bootstraps a checksum-verified micromamba into its private directory, assembles host tools from the checked-in explicit URL/SHA-256 lock, installs pinned Python build dependencies and uses conda-pack to create a relocatable runtime. Micromamba/Conda need not be installed or run by the consumer. It downloads the official checksum-verified Zephyr SDK 0.16.9 minimal bundle and ARM compiler. Only the producer fetches ZMK/Zephyr modules.

`--source-cache /path/to/prepared-west-workspace` can seed the sources instead of downloading them again; the producer verifies the ZMK commit and records the resolved west manifest. Use an immutable, dedicated seed: files are hardlinked on the same filesystem, with copying as a fallback. The resulting files remain valid if the seed is removed. Do not use a personal configuration repository: generated configuration is a separate synthetic fixture by default.

Use a new root for each package attempt. Failed/partial packages are not automatically deleted. If tools and SDK were fully prepared but source preparation was interrupted, inspect/remove only the incomplete `bundle/sources` directory and resume with `--finish-sources`. The output is `build/native-prototype/bundle/`, including:

- Unrelocated private runtime, SDK and prepared sources.
- `bundle.json` with platform/schema/ZMK revision and a toolchain identity derived from the provenance records. Cache reuse requires the same identity and installation paths; this identity is not a signed package integrity guarantee.
- `provenance/` with the host package lock, Python freeze, SDK/bootstrap checksums and frozen dependency manifest.

Conda packages contain installation prefixes. Each consumer copies the runtime into its final cache directory and executes the bundled Python/conda-unpack there. **Do not run conda-unpack on the distributable runtime.** An installed cache cannot be moved; select a new cache if the location changes.

## Compile on a consumer machine

Move/copy the prepared bundle and the static executable to the machine under test. No producer tools need to be available there.

```sh
./native-build-prototype --bundle /path/to/bundle --work /path/to/experiment
```

The pinned Zephyr splits spaces in devicetree paths. The direct `--bundle` CLI therefore requires **bundle and compiler-cache paths without whitespace or semicolons**. Project/output paths may contain spaces: pass `--cache /path/without-spaces` to place compiler inputs there. The [managed provider](native-environments.md) now selects physical compatible inputs/cache automatically for stores with spaces/Unicode/punctuation; ordinary installed paths keep their existing cache. Temporary views may add preparation time/disk usage and do not require repeated component downloads.

The default fixture uses Sofle nice!nano/SuperMini, a macro and an ABNT2 key. It never reads the desktop's saved project. To test central dongle, status synchronization and portrait display generation:

```sh
./native-build-prototype --bundle /path/to/bundle --work /path/to/experiment \
  --variant nice_nano_v2_dongle --status-sync
```

For an explicitly selected exported project, pass `--project /path/to/project.json`. The command registers Sofle v2, Lily58 and Silakka54 Wireless; select a synthetic fixture with `--keyboard lily58` or `--keyboard silakka54_wireless`. Legacy ZMK revisions, additional external plugin modules and user `ZMK_EXTRA_MODULES` arguments are rejected rather than silently using an incompatible package or dropping a user's module. The thin package also rejects targets outside its explicit board list before preparing a cache; it does not include the RP2040 wired Silakka toolchain.

The command uses the real generator, saved project snapshot, build manager and UF2 validation. It replaces inherited PATH/Python/CMake/Zephyr/compiler settings and redirects HOME, temporary files and caches into the experiment directory. Development tools found through PATH come from the package; Windows additionally exposes System32 for OS components. It does not run `west update`, `west zephyr-export`, pip or a package manager during compilation. Linux cancellation terminates the process group, including compiler children. Windows starts the process suspended, assigns it to a Job Object before resuming it and terminates the job on cancellation/launcher exit. One cache cannot be used by simultaneous native jobs; an interrupted lock needs inspection before manual removal.

## Shared nRF52840 components

Selecting keyboard models is useful for presentation, but most download weight is shared. Sofle, Lily58 and Silakka Wireless use the same compiler, Zephyr/Nordic sources and host tools. Their model-specific definitions are small and already provided by the application/generator. Downloading a complete toolchain for each keyboard would duplicate hundreds of megabytes.

The prototype therefore splits the prepared package into host runtime, nRF52840 SDK and pinned sources. The [managed installer and desktop settings](native-environments.md) install/reuse pinned components for the selected keyboard/variant and report tool/cache sizes. Host tools/SDK are OS-specific; reusing a bit-identical source archive between operating systems is not yet validated. The desktop offers explicit experimental selection; there is no first-launch wizard.

To derive and measure a thin package from an immutable full Linux package:

```sh
python3 scripts/native_minimal_bundle.py \
  --base build/native-prototype/bundle \
  --output build/native-prototype/nrf52840-bundle \
  --components build/native-prototype/components
```

Use fresh output directories. The SDK retains the Cortex-M4 hard-float multilib used by nice!nano v2 and XIAO nRF52840, common compiler/includes and required libraries; other ARM/Thumb variants, GDB and host-tool installers are omitted. The standalone frozen west profile retains 13 modules rather than every Zephyr platform. ZMK/Zephyr Git metadata is kept for revision/version checks; other modules omit `.git`. The unrelocated runtime remains intact because deleting files recorded by conda-unpack would invalidate relocation.

The component directory contains three archives, a JSON catalog with SHA-256/download/unpacked sizes, `bundle.json` and `provenance/`. To assemble the prototype manually, verify the catalog hashes, extract all three archives into one fresh bundle directory and copy the descriptor/provenance files there. These are local artifacts, not published release downloads. The catalog is not signed; authenticated distribution, an installer and complete license notices remain prerequisites for a consumer-facing feature.

## Native Windows experiment

The Windows-only producer installs nothing globally and uses a separate explicit Windows conda package lock, the official Windows ARM SDK archives and a checksum-verified portable DTC archive. It clones only the frozen source profile. Both `core.autocrlf=false` and `core.eol=lf` are set before checkout: ZMK's `text=auto` attributes otherwise convert canonical sources on Windows, breaking the existing strict reconnection-repair hash check. The producer verifies that the central source bytes match its Git blob; the repair guard remains unchanged.

```powershell
python scripts/native_windows_bundle.py --root C:/zmn-producer
go build -o native-probe.exe ./cmd/native-build-prototype
./native-probe.exe --bundle C:/zmn-producer/bundle --cache C:/zmn-cache `
  --work 'C:/consumer João' --variant nice_nano_v2_dongle --status-sync
```

The dedicated `Native firmware prototype` workflow assembles these tools on Windows, tests process-tree cancellation and executes the real provider with developer-tool PATH entries removed and deliberately invalid external Python/CMake/SDK variables. It uploads UF2s/logs/provenance, not installers or releases. Runner tool isolation is not the same as testing a clean Windows end-user installation, hardware, or every Windows username/path configuration.

## Controlled compiler comparison

```sh
python3 scripts/native_prototype_compare.py --bundle /path/to/thin-bundle \
  --config /path/to/generated/config --work /path/to/fresh-comparison
```

This harness runs image tools and private native tools **sequentially in the same Linux container**, using the same frozen source/config snapshot, paths, Docker volume, two-CPU/2-GiB limit, two compiler workers and offline environment. Each run starts with empty build/settings directories, pristine targets and ccache disabled. Both use the same explicit Zephyr package/generated module registration. Runtime copying/relocation is measured separately. UF2 block magic, alignment and nRF52840 family are checked before recording results; logs, effective configs and artifacts are retained. Only its own temporary container/volume are removed.

This controls compiler throughput and filesystem/resource differences. It does **not** measure the complete application Docker provider, host-native performance, Docker Desktop VM startup, downloads or installation. The native host/clean-OS provider tests remain separate evidence. A single ordered pair is not a statistical benchmark.

Pass `--components /path/to/components` instead of `--bundle` to verify archive/descriptor checksums and assemble the package inside the fixture before either timed run. This also checks that the prepared download components can reconstruct a working package. Preparation/relocation is excluded from compilation timing.

The generated configuration is registered explicitly with `ZMK_EXTRA_MODULES` when it contains `zephyr/module.yml`; otherwise dongle/OLED symbols would be missing because the prepared west manifest lives elsewhere. `Zephyr_DIR` is supplied directly rather than registering a CMake package globally.

Prepared sources can be mounted read-only; only the relocated runtime, build output and private settings need a writable cache. This avoids duplicating all Zephyr sources for each installation. Build output is currently pristine per target, matching the existing Docker provider. Incremental compilation is a separate optimization. Complete logs, saved fixture, checksums and artifacts are under `experiment/builds/JOB_ID/`; `last-build.json` contains the latest result. No firmware is flashed.

For the Docker comparison, use the same fixture/variant:

```sh
./native-build-prototype --docker-baseline --work /path/to/docker-comparison
```

## Bare-OS validation fixture

After a native host build, maintainers can run the consumer in an Ubuntu 22.04 fixture:

```sh
python3 scripts/native_prototype_smoke.py \
  --bundle build/native-prototype/bundle \
  --binary build/native-prototype/native-build-prototype \
  --work build/native-prototype/clean-fixture --status-sync
```

Docker is used only to supply a clean test operating system. The consumer has no Docker executable/socket and uses the same native provider as on the host. The fixture asserts that system Python, Git, CMake, Ninja and GCC are absent, disables networking, mounts the package/binary read-only, limits resources to two CPUs/2 GiB, and keeps writable runtime/build/output directories separate. The producer's staging directories and the host's development tools are not mounted. The output folder inside the fixture intentionally contains a space/accent; the compiler cache has a compatible path.

## First results — 2026-12-01

| Case | Validated UF2s | Observed total |
| --- | --- | --- |
| Native Pop!_OS 22.04, external PATH/Python/CMake/SDK settings deliberately invalid | 4: halves and two reset targets | 242.52 s |
| Native repeat after interrupting a real compiler job, reusing the runtime | 4 | 254.31 s |
| Offline/read-only Ubuntu 22.04 fixture, central dongle, relay and portrait OLEDs | 5: dongle, halves and two reset targets | 528.86 s |

These are validation timings, **not a controlled performance comparison with Docker**. Native builds used two compiler jobs; the fixture also limited CPU/memory. The repeat and fixture overlapped on a shared host, and filesystem layouts differ. Builds remain pristine per target. Runtime setup took approximately 14 seconds in the first successful native run and 13 seconds in the clean fixture, inferred from job/start and runtime-ready timestamps; the repeat reused the prepared runtime.

The real cancellation trial returned in 0.16 seconds after interruption, reported `cancelled`, left no processes working in the private cache and released the lock. The unit test additionally exercises a child in a separate process group, so termination gives supervisors a chance to stop their children. This does not constitute validation of arbitrary third-party build scripts.

Effective configs confirm relay/reconnection repair enabled and deep sleep disabled on the dongle; both peripherals retain sleep and enable relay/custom portrait OLEDs. The original upstream central source SHA-256 remains `46455685cbaa16e4508a70fdd27ca5301f0288165efd6b343598eb963c9b0f3b`.

The unoptimized prepared package contains approximately **429 MiB runtime + 1,082 MiB SDK + 2,779 MiB sources**, about **4.2 GiB of logical uncompressed content**, before consumer build caches. It includes unused Zephyr modules and ARM SDK variants. The runtime archive alone is about 164 MiB; the full package's compressed size was not measured. Size reduction is required before treating this as an end-user installer.

Preparation reused an immutable, predownloaded west source seed. Host packages were reproduced offline from the explicit SHA-256 lock. The source-fetch path from an entirely new network workspace was not exercised end-to-end in this round. Full Go race/vet, 32 Python tests and the documentation build passed; cross-compiling Go checks code portability, not native firmware support on Windows/macOS. No personal project was loaded, hardware flashed, desktop provider changed, version bumped or release published.

## Second-phase results — 2026-12-02

The thin Linux package was compiled on the host with deliberately invalid external PATH/Python/CMake/SDK variables. Sofle dongle/relay/portrait/reset produced five UF2s in 287.79 s, Lily58 produced two in 169.58 s and Silakka54 Wireless produced two in 156.74 s. Both additional keyboards reused the Sofle runtime/cache and required no additional tool download. These host timings validate compatibility; they are not the controlled comparison below.

| Linux component | Unpacked regular-file bytes | Compressed download |
| --- | ---: | ---: |
| Private runtime | 444,752,987 | 171,426,684 |
| Thin nRF52840 SDK | 263,600,406 | 87,639,722 |
| Frozen sources | 947,140,693 | 377,811,462 |
| **Total** | **1,655,494,086 (~1.54 GiB)** | **636,877,868 (~607 MiB)** |

Descriptor/provenance adds about 21 KiB. The unpacked package is approximately 63% smaller than the first ~4.2-GiB bundle; consumer runtime copies and compiler caches require additional disk space. A full original compressed package was not measured, so this is not a claimed 63% reduction in download size. The host runtime was not trimmed.

The component archives were checksum-verified and extracted inside the comparison fixture, reconstructing a working package. Sequential builds of the same five targets then produced:

| Tools in the controlled Linux fixture | Compile time |
| --- | ---: |
| Official Docker image tools/SDK | 221.50 s |
| Private native tools/thin SDK | 225.24 s |

The native run was 1.7% longer in this single ordered pair; no statistically meaningful speed difference is established. Runtime copy/relocation took 21.51 s separately. Both had two CPU cores, 2 GiB, two compiler workers, empty/pristine build/settings state, ccache disabled, no networking and the same sources/configuration/volume/paths. **All five UF2 files and all five final `.config` files were byte-identical across the two tool sets.** The original upstream central source hash remained unchanged. Configuration snapshot SHA-256: `931acd23ec8bfccf41ed33dd6d84e711213344321f6b7453619ec3b013eb221b`. This is compiler-throughput evidence, not a complete Docker-provider or host-vs-VM performance comparison.

[Native Windows CI](https://github.com/Henriquex25/Z-MapFlow/actions/runs/46810885165) assembled the Windows package from fresh downloads/clones and generated five Sofle dongle/relay/portrait/reset UF2s in 333.34 s with developer-tool PATH entries removed. All downloaded artifacts identify the nRF52840 UF2 family (`0xADA52840`). Native Windows process-tree cancellation passed in 0.04 s. This validates actual firmware execution of the Windows tools, rather than only cross-compiling Go; no Windows hardware/GUI/clean-end-user-machine validation is claimed. An initial run exposed CRLF conversion in the source checkout, fixed with explicit `core.eol=lf` and a Git-blob byte comparison rather than weakening the reconnection repair guard. Private Python now explicitly uses UTF-8, independent of the Windows locale.

Full Go race/vet, 36 Python tests, the documentation build and normal Linux/Windows app CI passed in that round. The extra native Windows workflow retains build logs, UF2s, provenance, package sizes and effective configuration for inspection. Local experiment records are under `build/native-prototype/stage2/`; large packages/caches are ignored. Docker remained the app default; that measurement round did not include desktop integration. The later [managed desktop phase](native-environments.md) adds experimental preferences and preparation controls, with publication and hardware validation still pending.

## Acceptance and remaining work

- Compile on a clean machine without relying on a preinstalled development environment; test offline after preparation.
- Repeat at a different installation path, including spaces/non-ASCII characters.
- Compare first preparation, first build and repeat build separately; record package/disk sizes and memory.
- Check ordinary halves, dongle relay/portrait/reset targets, actual UF2 family and generated effective configuration.
- Test interrupted jobs and cache isolation. Physical keyboard validation remains separate.
- Windows packages now compile actual firmware in CI; macOS remains deferred. Cross-compiling this Go command alone does not validate a host toolchain.
- Before publication: complete license notices, supported OS/library baselines, clean-machine and hardware tests, retained/versioned hosted assets and controlled dependency updates. Embedded package identities, installation/repair/removal and desktop build/flash provenance are implemented in the managed phase.

The managed phase adds a settings UI and stages unpublished native environment assets. It does not change the keyboard project schema, app version or updater behavior, and does not publish releases.
