#!/usr/bin/env python3
"""Producer-side Linux experiment; never installs into the host environment.

The consumer uses the resulting bundle, not micromamba or this producer script.
Package reproducibility records are captured under provenance/. This is not a
production downloader/updater or a security sandbox.
"""
import argparse
import hashlib
import json
import os
import platform
from pathlib import Path
import shutil
import subprocess
import tarfile
import urllib.request


ZMK = "4dd95d7840eb3d5a3f59bb29fbf1ab054715ef85"
SDK = "0.16.9"
MAMBA = (
    "https://conda.anaconda.org/conda-forge/linux-64/micromamba-2.3.3-0.tar.bz2",
    "e7274528ceb9c20d048a428d6c22d7e02e268f8ffb762c4c365422347c8b8ba2",
)
SDK_FILES = {
    f"zephyr-sdk-{SDK}_linux-x86_64_minimal.tar.xz":
        "b433f19b334cd15f4d7696a958dda214a7737cf41432900d076adce4253782a5",
    "toolchain_linux-x86_64_arm-zephyr-eabi.tar.xz":
        "81162a8326e3cb82fcc53f20528aa7abec29a0bf8376fa009e0c887ba864aaf8",
}
# Required by the pinned Zephyr for real ARM/UF2 builds, not its unrelated
# simulators, documentation, flashing/debugging or test hardware integrations.
PYTHON_PACKAGES = ["west==1.4.0", "pyelftools==0.32", "PyYAML==6.0.2",
                   "pykwalify==1.8.0", "intelhex==2.3.0", "colorama==0.4.6",
                   "docopt==0.6.2", "python-dateutil==2.9.0.post0",
                   "ruamel.yaml==0.18.10", "ruamel.yaml.clib==0.2.12", "six==1.17.0"]


def download(url, expected, cache):
    path = cache / url.rsplit("/", 1)[-1]
    if not path.exists():
        temporary = path.with_suffix(path.suffix + ".part")
        print("Downloading", url, flush=True)
        urllib.request.urlretrieve(url, temporary)
        temporary.replace(path)
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    actual = digest.hexdigest()
    if actual != expected:
        raise RuntimeError(f"SHA-256 mismatch: {path}")
    return path


def extract(archive, destination):
    destination.mkdir(parents=True, exist_ok=True)
    with tarfile.open(archive) as stream:
        stream.extractall(destination, filter="data")


def command(args, env=None, cwd=None, output=None):
    print("Running:", " ".join(map(str, args)), flush=True)
    result = subprocess.run(list(map(str, args)), env=env, cwd=cwd, check=True,
                            stdout=subprocess.PIPE if output else None)
    if output:
        output.write_bytes(result.stdout)


def write_manifest(bundle, platform_name="linux/amd64"):
    digest = hashlib.sha256()
    for path in sorted((bundle / "provenance").iterdir()):
        digest.update(path.name.encode() + b"\0" + path.read_bytes() + b"\0")
    (bundle / "bundle.json").write_text(json.dumps({
        "schema": 1, "platform": platform_name, "zmkRevision": ZMK,
        "toolchainId": digest.hexdigest(),
    }, indent=2) + "\n")


def link_or_copy(source, destination):
    # Producer seed workspaces must be immutable. A hardlink remains valid when
    # the seed is removed and becomes an ordinary file when the bundle is packed.
    try:
        os.link(source, destination)
        return destination
    except OSError:
        return shutil.copy2(source, destination)


def prepare_sources(root, bundle, runtime, source_cache):
    sources = bundle / "sources"
    sources.mkdir()
    provenance = bundle / "provenance"
    source_env = {
        "PATH": str(runtime / "bin"), "HOME": str(root / "producer-home"),
        "LANG": "C.UTF-8", "PYTHONNOUSERSITE": "1",
        "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull,
        "WEST_CONFIG_SYSTEM": os.devnull, "WEST_CONFIG_GLOBAL": os.devnull,
    }
    Path(source_env["HOME"]).mkdir(exist_ok=True)
    manifest = ("manifest:\n  projects:\n    - name: zmk\n"
                "      url: https://github.com/zmkfirmware/zmk\n"
                f"      revision: {ZMK}\n      import: app/west.yml\n"
                "  self:\n    path: config\n")
    (sources / "config").mkdir()
    (sources / "config/west.yml").write_text(manifest)
    if source_cache:
        for entry in source_cache.resolve().iterdir():
            if entry.name in {"build", "config", ".west"} or entry.name.startswith("."):
                continue
            if entry.is_dir():
                shutil.copytree(entry, sources / entry.name, symlinks=True, copy_function=link_or_copy)
        (sources / ".west").mkdir()
        (sources / ".west/config").write_text("[manifest]\npath = config\nfile = west.yml\n[zephyr]\nbase = zephyr\n")
    else:
        command([runtime / "bin/python", "-I", "-m", "west", "init", "-l", "config"], source_env, sources)
        command([runtime / "bin/python", "-I", "-m", "west", "update", "--fetch-opt=--filter=tree:0"], source_env, sources)
    head = subprocess.check_output([runtime / "bin/git", "-C", sources / "zmk", "rev-parse", "HEAD"], env=source_env, text=True).strip()
    if head != ZMK:
        raise RuntimeError(f"source cache has unexpected ZMK revision: {head}")
    command([runtime / "bin/python", "-I", "-m", "west", "manifest", "--freeze", "--active-only"], source_env, sources,
            output=provenance / "west-frozen.yml")
    (provenance / "downloads.json").write_text(json.dumps({"micromamba": MAMBA, "sdk": SDK_FILES}, indent=2) + "\n")
    write_manifest(bundle)
    print("Bundle prepared:", bundle, flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, required=True,
                        help="dedicated producer directory; use build/native-prototype")
    parser.add_argument("--source-cache", type=Path,
                        help="optional IMMUTABLE west workspace at the pinned revision (hardlinked when possible)")
    parser.add_argument("--finish-sources", action="store_true",
                        help="resume after tools/SDK preparation, with no partial sources directory")
    args = parser.parse_args()
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        parser.error("this first producer experiment supports Linux x86_64 only")
    root = args.root.resolve()
    if root == Path(__file__).resolve().parents[1]:
        parser.error("use a dedicated producer directory, not the repository root")
    downloads = root / "downloads"
    downloads.mkdir(parents=True, exist_ok=True)
    # Keep Go's ./... discovery from traversing large third-party source trees
    # when an experiment is prepared inside this repository's build directory.
    boundary = root / "go.mod"
    if not boundary.exists():
        boundary.write_text("module zmapflow-native-experiment\n\ngo 1.25.0\n")
    bundle = root / "bundle"
    staging = root / "staging/runtime"
    if args.finish_sources:
        for required in [staging / "bin/python", bundle / "runtime/bin/python", bundle / "sdk/arm-zephyr-eabi/bin/arm-zephyr-eabi-gcc", bundle / "provenance/python-requirements.lock"]:
            if not required.is_file():
                parser.error(f"cannot resume without {required}")
        if (bundle / "bundle.json").exists() or (bundle / "sources").exists():
            parser.error("resume requires an unfinished package and no partial sources directory")
        prepare_sources(root, bundle, staging, args.source_cache)
        return
    if bundle.exists():
        parser.error("bundle already exists; use a fresh root for a new package")
    bootstrap = root / "bootstrap"
    archive = download(*MAMBA, downloads)
    extract(archive, bootstrap)
    mamba = bootstrap / "bin/micromamba"
    mamba_env = dict(os.environ, MAMBA_ROOT_PREFIX=str(root / "mamba"),
                     PIP_CACHE_DIR=str(root / "pip-cache"),
                     PIP_CONFIG_FILE=os.devnull, PYTHONNOUSERSITE="1")
    mamba_env.pop("CONDARC", None)
    lock = Path(__file__).resolve().parent / "native-prototype/host-tools-linux-64.lock"
    if not (staging / "conda-meta/history").exists():
        command([mamba, "--no-rc", "create", "--yes", "--prefix", staging,
                 "--file", lock], mamba_env)
    python = staging / "bin/python"
    command([python, "-I", "-m", "pip", "install", "--disable-pip-version-check", "--no-build-isolation", "--no-deps",
             *PYTHON_PACKAGES], mamba_env)
    provenance = bundle / "provenance"
    provenance.mkdir(parents=True)
    shutil.copyfile(lock, provenance / "host-tools-linux-64.lock")
    command([python, "-I", "-m", "pip", "freeze", "--all"], mamba_env,
            output=provenance / "python-requirements.lock")
    # Conda packages contain hard-coded installation prefixes. Pack and unpack at
    # a DIFFERENT destination to test relocation; copying the env is insufficient.
    command([python, "-I", staging / "bin/conda-pack", "--prefix", staging,
             "--output", root / "runtime.tar.gz", "--format", "tar.gz", "--compress-level", "1"], mamba_env)
    extract(root / "runtime.tar.gz", bundle / "runtime")
    # Leave the distributable runtime unrelocated. Each consumer copies it into
    # its own cache and runs conda-unpack THERE; relocating here would bake this
    # producer's path into the distributed package.
    runtime = staging
    sdk_archives = {}
    for name, expected in SDK_FILES.items():
        url = f"https://github.com/zephyrproject-rtos/sdk-ng/releases/download/v{SDK}/{name}"
        sdk_archives[name] = download(url, expected, downloads)
    sdk_stage = root / "staging/sdk"
    extract(sdk_archives[f"zephyr-sdk-{SDK}_linux-x86_64_minimal.tar.xz"], sdk_stage)
    shutil.move(str(sdk_stage / f"zephyr-sdk-{SDK}"), bundle / "sdk")
    extract(sdk_archives["toolchain_linux-x86_64_arm-zephyr-eabi.tar.xz"], bundle / "sdk")
    prepare_sources(root, bundle, runtime, args.source_cache)


if __name__ == "__main__":
    main()
