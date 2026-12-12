#!/usr/bin/env python3
"""Stage flat, versioned native assets for review. Never creates a release.

Input is an already produced component directory. Archives are verified and
hardlinked where possible. Each OS is staged separately, then its registry entry
is reviewed and copied into internal/compilation/packages.json.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil


def sha(path):
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def stage(source, output, tag, metadata_only=False):
    source, output = Path(source), Path(output)
    catalog = json.loads((source / "catalog.json").read_text())
    platform = catalog["platform"].replace("/", "-")
    prefix = f"native-{platform}"
    if output.exists():
        raise ValueError("Output must be a new directory")
    if not tag.startswith("native-env-") or any(c not in "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._" for c in tag):
        raise ValueError("Use a native-env-* prerelease tag")
    output.mkdir(parents=True)

    def copy(name, dest, digest, size):
        path = source / name
        if path.stat().st_size != size or sha(path) != digest:
            raise ValueError(f"Invalid package input: {name}")
        try:
            os.link(path, output / dest)
        except OSError:
            shutil.copyfile(path, output / dest)

    for component in catalog["components"]:
        old = component["archive"]
        component["archive"] = f'{prefix}-{component["id"]}.tar.gz'
        if not metadata_only:
            copy(old, component["archive"], component["sha256"], component["downloadBytes"])
    for descriptor in catalog["descriptorFiles"]:
        name = f'{prefix}-{descriptor["path"].replace("/", "-")}'
        descriptor["download"] = name
        copy(descriptor["path"], name, descriptor["sha256"], descriptor["bytes"])
    name = f"{prefix}-catalog.json"
    (output / name).write_text(json.dumps(catalog, indent=2) + "\n")
    bundle = json.loads((source / "bundle.json").read_text())
    entry = dict(id=sha(output / name), platform=catalog["platform"],
                 zmkRevision=catalog["zmkRevision"], boards=catalog["boards"],
                 toolchainId=bundle["toolchainId"], published=False,
                 source=dict(url=f"https://github.com/Henriquex25/Z-MapFlow/releases/download/{tag}/{name}", sha256=sha(output / name)),
                 downloadBytes=sum(c["downloadBytes"] + sum(p["downloadBytes"] for p in c.get("upstream", [])) for c in catalog["components"]),
                 unpackedBytes=sum(c["unpackedBytes"] for c in catalog["components"]))
    (output / "registry-entry.json").write_text(json.dumps(entry, indent=2) + "\n")
    (output / "STAGING.txt").write_text(
        "Unpublished experimental environment. Review provenance/licenses and registry pin before distribution.\n"
        + ("METADATA ONLY: archives are absent; this directory cannot install an environment.\n" if metadata_only else "")
        + "Publish as a separate prerelease, never as the latest app release.\n")
    return entry


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--metadata-only", action="store_true", help="Review catalog pins without archives; not distributable")
    args = parser.parse_args()
    print(json.dumps(stage(args.source, args.output, args.tag, args.metadata_only), indent=2))
