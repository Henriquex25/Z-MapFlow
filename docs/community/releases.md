# Publishing releases

## Repository setup

The repository and releases must be public for anonymous community downloads and update checks. Configure **Settings → Pages → Source: GitHub Actions** for the documentation. Scripts do not change repository visibility.

Consider requiring CI on the main branch and enable GitHub’s private vulnerability reporting.

## One version source

Change **only `VERSION` at the repository root** to bump the app version. It contains `MAJOR.MINOR.PATCH`, optionally followed by `-beta.N` or `-rc.N` for experimental releases, without a `v` prefix.

The entry point embeds this root file and initializes the shared version before the app starts. The CLI, header badge, updater, native Wails package metadata and release scripts all read it. The frontend has no independent app version. The Wails wrapper supplies derived native metadata only during a build.

## Build a release draft

1. Merge the changes you want to release into `main`.
2. Update the root `VERSION` file, for example to `0.1.1`, commit and push to `main`.
3. Wait for **CI** to complete successfully for that exact commit, including the app and documentation jobs.
4. Open **GitHub → Actions → Build release draft → Run workflow**, select **main** and run it.
5. Wait for the workflow to finish. It checks the version and prior CI, builds Linux and Windows x64, verifies the package checksums and creates a **draft** release named `v0.1.1`, with all assets and generated release notes.

The workflow must be merged into the default branch before the manual button becomes available. See [GitHub's manual workflow instructions](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow).

The workflow runs only when manually requested. You do not need to create or push a tag yourself. The draft uses `v` followed by `VERSION` and targets the commit selected when the workflow was started, even if `main` advances during the build. The workflow never publishes the release automatically.

If CI is still running or failed for that commit, draft generation stops before the build. A build failure does not create a release. If asset upload fails, a partial draft can remain: keep it unpublished and rerun after fixing the failure. A retry can refresh the assets of an existing draft for the same commit without changing its title or notes. A draft for another commit is rejected; remove that draft or increment `VERSION`. Published releases cannot be overwritten by this workflow.

## Review and publish manually

1. Open **GitHub → Releases** and edit the generated draft.
2. Check its version, title, notes and the five assets listed below. Download and test the installation package before publishing. Resolve any upload failure before publishing a partial draft.
3. Keep it as a stable release, select **Set as the latest release** and choose **Publish release**.

Drafts and prereleases stay outside the updater. After publication as **Latest**, installed apps check it at startup and offer to update when its version is newer than their embedded version. An app already running `0.1.0` will not offer an update to `0.1.0`; use a higher version for subsequent changes.

Never reuse a published version or move a published tag. Publish a new version to correct an artifact. Stable releases use `MAJOR.MINOR.PATCH`; experimental releases use the separate flow below.

## Complete application prereleases

For community testing from a feature branch, set `VERSION` to a beta/rc version (for example `0.5.0-beta.1`) and add `docs/releases/0.5.0-beta.1.md`. After CI passes for that exact branch commit, dispatch **Build release draft** on that branch with **prerelease** checked. The workflow builds both application packages and creates an unpublished prerelease draft with those notes. Review the installers and publish with **Pre-release** selected, leaving **Latest** unchanged. Stable releases still require successful push CI on `main`.

Compiler-only `native-env-*` prereleases supply tools to the application; they do not contain the desktop app. A community beta must include the application installers and reference publicly available, verified compiler packages. Testers download the application beta manually from the [full releases list](https://github.com/Henriquex25/Z-MapFlow/releases); stable apps do not offer beta updates. Once the corresponding stable version is published as Latest, a beta installation can update to it, including `0.5.0-beta.1` → `0.5.0`.

## Promote the integrated compiler to an application release

For `0.5.0`, keep **Integrated (experimental)** labelled as such in the app and documentation. Merge its tested feature PR with root `VERSION` set to `0.5.0`, wait for successful push CI on the resulting `main` commit, then run **Build release draft** on `main` without the prerelease option. The workflow produces a draft with Linux/Windows application assets. Review their checksums and installation, replace the generated summary with the reviewed [0.5.0 release notes](../releases/0.5.0), then publish the draft as **Latest**, with **Pre-release** off. Do not republish beta assets under the stable tag: the version and release binaries must match.

Keep the pinned public `native-env-*` compiler dependency release separate. It contains tools, not an extra app installer; users install only Z-MapFlow. The app downloads and verifies the platform's pinned packages on first use, then reuses them offline. This keeps the app download smaller and does not require Docker for supported integrated profiles. A later ZMK/toolchain change needs new reviewed packages and an app catalog update; the stable app does not follow new tool releases automatically.

## Assets and update contract

- `z-mapflow_VERSION_linux_amd64.tar.gz`: initial installation package, icon, license and installer.
- `z-mapflow_linux_amd64`: executable consumed by the updater.
- `z-mapflow_VERSION_windows_amd64_setup.exe`: per-user Windows installer, shortcuts, WebView2 bootstrapper and notices.
- `z-mapflow_windows_amd64.exe`: Windows executable consumed by the updater.
- `checksums.txt`: combined SHA-256 manifest for all four assets.

Asset names are part of the updater contract. Downloads come from `Henriquex25/Z-MapFlow`; the app rechecks the chosen release, verifies bytes and runs `--version` before replacement to check the version and runtime libraries. Keep release publishing rights limited to trusted maintainers.

A complete previous executable is retained as `.previous`. Replacement is atomic and immediate launch failures trigger rollback. Problems that occur after the GUI opens may require manual restoration; test the installed package before announcing it.

## Local build and package

```sh
python3 scripts/wails.py build -tags webkit2_41
python3 scripts/package_release.py
```

On Windows, with NSIS on PATH:

```powershell
python scripts/wails.py build -platform windows/amd64 -webview2 embed -nsis -installscope user -skipbindings -m -nosyncgomod
python scripts/package_windows.py
```

The packager rejects an executable whose reported version differs from the central file. No version argument or version linker override is needed.

Before announcing a release, check installation, version display, import, firmware building and updating from an earlier version in a temporary user profile. CI does not validate physical keyboard behavior. The CI Windows job runs native updater tests plus an installation/uninstallation smoke test and uploads a temporary test package. Physical keyboard behavior and the desktop GUI still need validation on Windows. Windows builds are currently unsigned; macOS packaging and code signing remain future work. The release workflow waits for both package jobs and verifies both manifests before creating a draft; one platform failing cannot produce a new partial-platform release.

## Release notes in the app

The update dialog renders the GitHub release body as Markdown with GitHub-style tables, task lists, strikethrough, autolinks and footnotes. Use Markdown headings/lists/links/code blocks when editing a draft. Raw HTML and generated HTML comments are ignored; use Markdown syntax for content you want displayed in the app. Web links open in the system browser. Notes retain the author's language. The renderer loads only when the user expands the notes.
