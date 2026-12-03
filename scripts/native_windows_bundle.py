#!/usr/bin/env python3
"""Produce a private Windows nRF52840 package; no winget/system installs.

Only the producer needs Python/Go. The consumer receives a prepared package.
"""
import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import zipfile

from native_bundle_prototype import download, extract, command, PYTHON_PACKAGES, write_manifest
from native_minimal_bundle import build_minimal, components, logical_size, PROFILE
from native_package_info import fetch, locked_packages
from native_windows_runtime import ORIGINAL_PACKAGES


MAMBA_URL = "https://conda.anaconda.org/conda-forge/win-64/micromamba-2.3.3-0.tar.bz2"
MAMBA_SHA = "df531329cb3dd59d93f569bb597c715cc8ac239144718b5c530ca325d5d2e42d"
SDK_FILES = {
    "zephyr-sdk-0.16.9_windows-x86_64_minimal.7z": "dad0ce0163ad19688f5eec9192aa554bc3d1bb42f4534838b0172d4eb2f52900",
    "toolchain_windows-x86_64_arm-zephyr-eabi.7z": "e14aff6e51fba580016a9c5c6181308bb9770e655b297f105bd781edb3512532",
}
# Exact portable archive referenced by Microsoft's oss-winget.dtc manifest.
DTC_URL = "https://github.com/oss-winget/oss-winget-storage/raw/96ea1b934342f45628a488d3b50d0c37cf06012c/packages/dtc/1.6.1/dtc-msys2-1.6.1-x86_64.zip"
DTC_SHA = "7aac366f989fd2450d5e641e118734653ea29d0ddb7dbfa33521d57afe852ae3"


def find_tool(runtime, name):
    for sub in ["", "Library/bin", "Scripts", "Library/usr/bin", "Library/mingw64/bin", "Library/mingw-w64/bin"]:
        path = runtime / sub / (name + ".exe")
        if path.is_file():
            return path
    raise RuntimeError(f"{name}.exe missing from private runtime")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--components", type=Path, help="produce catalog/download archives in a fresh directory")
    parser.add_argument("--discard-intermediates", action="store_true", help="after packing, remove only this producer's private tool/source staging data")
    args = parser.parse_args()
    if args.discard_intermediates and not args.components:
        parser.error("--discard-intermediates requires --components")
    if platform.system() != "Windows":
        parser.error("run this producer on native Windows x64")
    root = args.root.resolve()
    if any(c.isspace() for c in str(root)) or ";" in str(root):
        parser.error("use a dedicated producer path without whitespace")
    if root == Path(__file__).resolve().parents[1]:
        parser.error("use a dedicated producer directory")
    if (root / "bundle").exists() or (root / "full").exists():
        parser.error("use a fresh producer root")
    downloads = root / "downloads"
    downloads.mkdir(parents=True, exist_ok=True)
    (root / "go.mod").write_text("module zmapflow-native-experiment\n\ngo 1.25.0\n")
    mamba_archive = download(MAMBA_URL, MAMBA_SHA, downloads)
    extract(mamba_archive, root / "bootstrap")
    mamba = root / "bootstrap/Library/bin/micromamba.exe"
    if not mamba.is_file():
        mamba = next((root / "bootstrap").rglob("micromamba.exe"))
    runtime = root / "staging/runtime"
    env = dict(os.environ, MAMBA_ROOT_PREFIX=str(root / "mamba"),
               PIP_CONFIG_FILE=os.devnull, PIP_CACHE_DIR=str(root / "pip-cache"),
               PYTHONNOUSERSITE="1")
    env.pop("CONDARC", None)
    lock = Path(__file__).parent / "native-prototype/host-tools-win-64.lock"
    command([mamba, "--no-rc", "create", "-y", "-p", runtime, "--file", lock.resolve()], env)
    private_bins = [runtime, runtime / "Library/bin", runtime / "Scripts", runtime / "Library/usr/bin", runtime / "Library/mingw64/bin", runtime / "Library/mingw-w64/bin"]
    env["PATH"] = os.pathsep.join(map(str, private_bins)) + os.pathsep + env.get("PATH", "")
    python = runtime / "python.exe"
    command([python, "-I", "-m", "pip", "install", "--disable-pip-version-check",
             "--no-build-isolation", "--no-deps", *PYTHON_PACKAGES], env)
    base = root / "full"
    provenance = base / "provenance"
    provenance.mkdir(parents=True)
    shutil.copyfile(lock, provenance / lock.name)
    command([python, "-I", "-m", "pip", "freeze", "--all"], env,
            output=provenance / "python-requirements.lock")
    command([python, "-I", runtime / "Scripts/conda-pack-script.py", "--prefix", runtime,
             "--output", root / "runtime.tar.gz", "--compress-level", "1"], env)
    extract(root / "runtime.tar.gz", base / "runtime")
    dtc = download(DTC_URL, DTC_SHA, downloads)
    with zipfile.ZipFile(dtc) as stream:
        for item in stream.infolist():
            dest = (base / "runtime/tools/dtc" / item.filename).resolve()
            if not dest.is_relative_to((base / "runtime/tools/dtc").resolve()):
                raise ValueError("unsafe DTC archive path")
        stream.extractall(base / "runtime/tools/dtc")
    sevenzip = find_tool(runtime, "7za")
    for name, sha in SDK_FILES.items():
        archive = download("https://github.com/zephyrproject-rtos/sdk-ng/releases/download/v0.16.9/" + name, sha, downloads)
        destination = root / "sdk-extract" if name.startswith("zephyr-sdk") else base / "sdk"
        command([sevenzip, "x", "-y", "-o" + str(destination), archive], env)
        if name.startswith("zephyr-sdk"):
            shutil.move(str(destination / "zephyr-sdk-0.16.9"), base / "sdk")
    git = find_tool(runtime, "git")
    source_env = dict(env, GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull, GIT_TERMINAL_PROMPT="0",
                      HOME=str(root / "producer-home"))
    (root / "producer-home").mkdir()
    profile = json.loads(PROFILE.read_text())
    sources = base / "sources"
    for project in profile["manifest"]["projects"]:
        dest = sources / project.get("path", project["name"])
        dest.mkdir(parents=True)
        command([git, "init", "-q", dest], source_env)
        command([git, "-C", dest, "config", "core.longpaths", "true"], source_env)
        command([git, "-C", dest, "config", "core.autocrlf", "false"], source_env)
        # ZMK's '* text=auto' otherwise uses core.eol=native on Windows even
        # with autocrlf=false. Keep checked-in source hashes identical to Linux.
        command([git, "-C", dest, "config", "core.eol", "lf"], source_env)
        command([git, "-C", dest, "remote", "add", "origin", project["url"]], source_env)
        command([git, "-C", dest, "fetch", "--depth=1", "origin", project["revision"]], source_env)
        command([git, "-C", dest, "checkout", "--detach", "FETCH_HEAD"], source_env)
    central = Path("app/src/split/bluetooth/central.c")
    canonical = subprocess.check_output([git, "-C", sources / "zmk", "show", "HEAD:" + central.as_posix()], env=source_env)
    if (sources / "zmk" / central).read_bytes() != canonical:
        raise RuntimeError("Windows checkout changed canonical ZMK source bytes")
    (provenance / "west-frozen.yml").write_text(json.dumps(profile, indent=2) + "\n")
    (provenance / "downloads.json").write_text(json.dumps({"micromamba": MAMBA_SHA, "sdk": SDK_FILES, "dtc": {"url": DTC_URL, "sha256": DTC_SHA}}, indent=2) + "\n")
    # Acquire the original archives before curating the owned, unrelocated
    # runtime. The desktop downloads these directly from their publishers.
    originals = {}
    for url, digest in locked_packages([lock]):
        name = url.rsplit("/", 1)[-1]
        for package in [*ORIGINAL_PACKAGES, "7za"]:
            if name.startswith(package + "-"):
                originals[package] = (url, digest, fetch(url, digest, downloads))
    zstd = next((runtime / "Library/bin").glob("*zstd*.dll"))
    inputs = root / "original-runtime-inputs.json"
    inputs.write_text(json.dumps(dict(archives={name: dict(url=value[0], sha256=value[1], path=str(value[2]))
        for name, value in originals.items()}, dtc=dict(path=str(dtc), url=DTC_URL, sha256=DTC_SHA))), encoding="utf-8")
    # A short-lived inspector owns libzstd's DLL handle. It exits before the
    # Windows producer discards its private staging tree.
    command([sys.executable, Path(__file__).with_name("native_windows_runtime.py").resolve(),
             "--bundle", base, "--inputs", inputs, "--zstd-library", zstd], env)
    write_manifest(base, platform_name="windows/amd64")
    build_minimal(base, root / "bundle")
    sizes = {name: logical_size(root / "bundle" / name) for name in ["runtime", "sdk", "sources"]}
    (root / "package-sizes.json").write_text(json.dumps({"unpackedBytes": sizes}, indent=2) + "\n")
    print(json.dumps({"unpackedBytes": sizes}, indent=2), flush=True)
    if args.components:
        component_root = args.components.resolve()
        if component_root.is_relative_to(root):
            parser.error("component output must be outside the disposable producer root")
        components(root / "bundle", component_root)
        if args.discard_intermediates:
            def writable(function, path, _error):
                os.chmod(path, 0o700)
                function(path)
            for name in ["staging", "full", "bundle", "mamba", "sdk-extract", "pip-cache"]:
                path = root / name
                if path.exists():
                    shutil.rmtree(path, onexc=writable)
            (root / "runtime.tar.gz").unlink(missing_ok=True)
    print("Prepared Windows package:", root / "bundle", flush=True)


if __name__ == "__main__":
    main()
