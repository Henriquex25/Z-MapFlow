#!/usr/bin/env python3
"""Build/measure the experimental nRF52840 pack from an immutable full bundle.

Components are shared by compatible keyboards, not duplicated per keyboard.
This producer does not install anything into the desktop app or publish assets.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import tarfile

from native_bundle_prototype import link_or_copy, write_manifest
from native_windows_runtime import component_identity


PROFILE = Path(__file__).parent / "native-prototype/nrf52840-west.json"
BOARDS = ["nice_nano@2.0.0//zmk", "xiao_ble//zmk"]
MULTILIB = "thumb/v7e-m+fp/hard"


def sdk_keep(relative):
    parts = PurePosixPath(relative).parts
    if any("hosttools-standalone" in p for p in parts):
        return False
    if any("gdb" in p for p in parts):
        return False
    if "arm" in parts:
        return False  # ARM-state multilibs; supported boards use Thumb Cortex-M4.
    if "thumb" in parts:
        suffix = "/".join(parts[parts.index("thumb"):])
        return suffix == MULTILIB or suffix.startswith(MULTILIB + "/") or MULTILIB.startswith(suffix + "/")
    return True


def copy_filtered(source, destination, keep):
    def ignore(directory, names):
        rel = Path(directory).relative_to(source)
        return [name for name in names if not keep((rel / name).as_posix())]
    shutil.copytree(source, destination, symlinks=True, ignore=ignore,
                    copy_function=link_or_copy)


def logical_size(root):
    return sum(p.stat().st_size for base, _, files in os.walk(root)
               for name in files if not (p := Path(base) / name).is_symlink())


def build_minimal(base, output):
    if output.exists():
        raise ValueError("use a new output directory; existing bundles are never overwritten")
    if output.resolve().is_relative_to(base.resolve()):
        raise ValueError("output must be outside the immutable base bundle")
    profile = json.loads(PROFILE.read_text())
    original = json.loads((base / "bundle.json").read_text())
    expected = next(p["revision"] for p in profile["manifest"]["projects"] if p["name"] == "zmk")
    if original["zmkRevision"] != expected:
        raise ValueError("base bundle has an incompatible ZMK revision")
    output.mkdir(parents=True)
    shutil.copytree(base / "provenance", output / "provenance", copy_function=link_or_copy)
    # Unrelocated runtime data remains untouched: conda-unpack's recorded files
    # must match the package. Runtime trimming requires repacking, not deletion.
    shutil.copytree(base / "runtime", output / "runtime", symlinks=True,
                    copy_function=link_or_copy)
    copy_filtered(base / "sdk", output / "sdk", sdk_keep)
    sources = output / "sources"
    (sources / "config").mkdir(parents=True)
    (sources / ".west").mkdir()
    (sources / "config/west.yml").write_text(json.dumps(profile, indent=2) + "\n")
    (sources / ".west/config").write_text("[manifest]\npath = config\nfile = west.yml\n[zephyr]\nbase = zephyr\n")
    for project in profile["manifest"]["projects"]:
        path = project.get("path", project["name"])
        destination = sources / path
        destination.parent.mkdir(parents=True, exist_ok=True)
        keep_git = project["name"] in {"zmk", "zephyr"}
        copy_filtered(base / "sources" / path, destination,
                      lambda rel, git=keep_git: git or ".git" not in PurePosixPath(rel).parts)
    (output / "provenance/profile-nrf52840.json").write_text(json.dumps({
        "family": "nrf52840", "boards": BOARDS, "multilib": MULTILIB,
        "manifest": profile,
    }, indent=2) + "\n")
    write_manifest(output, platform_name=original["platform"])
    metadata = json.loads((output / "bundle.json").read_text())
    metadata.update({"profile": "nrf52840", "boards": BOARDS})
    (output / "bundle.json").write_text(json.dumps(metadata, indent=2) + "\n")
    return metadata


def components(bundle, output):
    """Prepare local download-sized artifacts; no release/remote URLs implied."""
    if output.exists():
        raise ValueError("component destination already exists")
    if output.resolve().is_relative_to(bundle.resolve()):
        raise ValueError("component output must be outside the immutable bundle")
    output.mkdir(parents=True)
    metadata = json.loads((bundle / "bundle.json").read_text())
    catalog = {"schema": 1, "profile": "nrf52840", "boards": BOARDS,
               "zmkRevision": metadata["zmkRevision"], "platform": metadata["platform"],
               "components": []}
    for name in ["runtime", "sdk", "sources"]:
        archive = output / (name + ".tar.gz")
        with tarfile.open(archive, "w:gz", compresslevel=1, dereference=False) as stream:
            stream.add(bundle / name, arcname=name)
        digest = hashlib.sha256()
        with archive.open("rb") as stream:
            for block in iter(lambda: stream.read(1024 * 1024), b""):
                digest.update(block)
        sha = digest.hexdigest()
        component = {
            "kind": name, "id": name + "-" + sha[:16], "archive": archive.name,
            "sha256": sha, "downloadBytes": archive.stat().st_size,
            "unpackedBytes": logical_size(bundle / name),
        }
        upstream = bundle / "provenance/runtime-upstreams.json"
        if name == "runtime" and upstream.exists():
            component["upstream"] = json.loads(upstream.read_text(encoding="utf-8"))
            component["unpackedBytes"] += sum(p["unpackedBytes"] for p in component["upstream"])
            component["id"] = name + "-" + component_identity(component)[:16]
            catalog["schema"] = 2
        catalog["components"].append(component)
    # The small profile descriptor is separate, so changing its provenance does
    # not force a new download of the shared source/compiler archives.
    shutil.copyfile(bundle / "bundle.json", output / "bundle.json")
    shutil.copytree(bundle / "provenance", output / "provenance")
    descriptor = [output / "bundle.json", *sorted((output / "provenance").iterdir())]
    catalog["descriptorFiles"] = [{
        "path": path.relative_to(output).as_posix(),
        "sha256": hashlib.sha256(path.read_bytes()).hexdigest(),
        "bytes": path.stat().st_size,
    } for path in descriptor]
    (output / "catalog.json").write_text(json.dumps(catalog, indent=2) + "\n")
    return catalog


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--components", type=Path)
    args = parser.parse_args()
    build_minimal(args.base.resolve(), args.output.resolve())
    sizes = {p: logical_size(args.output / p) for p in ["runtime", "sdk", "sources"]}
    print(json.dumps({"unpackedBytes": sizes}, indent=2), flush=True)
    if args.components:
        print(json.dumps(components(args.output, args.components), indent=2), flush=True)


if __name__ == "__main__":
    main()
