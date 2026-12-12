#!/usr/bin/env python3
"""Collect shipped notices and declared package metadata for maintainer review.

This inventory reports archive contents; it is not a licensing approval and does
not substitute for reviewing corresponding-source requirements before publishing.
Compiler component bytes, catalog pins and toolchain identities are unchanged.
"""
import argparse
from email.parser import BytesParser
import hashlib
import json
from pathlib import Path, PurePosixPath
import re
import tarfile
import zipfile

from native_distribution import sha
from native_release import flat_name


def collect(folder):
    entry = json.loads((folder / "registry-entry.json").read_text(encoding="utf-8"))
    catalog_file = folder / flat_name(entry["source"]["url"].rsplit("/", 1)[-1])
    if catalog_file.is_symlink() or sha(catalog_file) != entry["id"]:
        raise ValueError("Unreviewed catalog identity")
    catalog = json.loads(catalog_file.read_text(encoding="utf-8"))
    prefix = flat_name("native-" + entry["platform"].replace("/", "-"))
    report_file = folder / (prefix + "-components.json")
    notices_file = folder / (prefix + "-notices.zip")
    if report_file.exists() or notices_file.exists() or report_file.is_symlink() or notices_file.is_symlink():
        raise ValueError("Notice outputs already exist; preserve reviewed files")
    report = dict(schema=1, environmentId=entry["id"], platform=entry["platform"],
                  status="review-required", condaPackages=[], pythonDistributions=[],
                  licenseFiles=[], archiveLinks=[], components=catalog["components"],
                  reviewNotes=["Review package notices and corresponding-source distribution before publication.",
                               "Declared license identifiers are copied from package metadata without interpreting their terms."])
    try:
        seen_notices = set()
        with zipfile.ZipFile(notices_file, "x", compression=zipfile.ZIP_DEFLATED) as notices:
            for component in catalog["components"]:
                archive = folder / flat_name(component["archive"])
                if archive.is_symlink() or sha(archive) != component["sha256"]:
                    raise ValueError("Component archive does not match the trusted catalog")
                with tarfile.open(archive, "r|gz") as stream:
                    for member in stream:
                        path = PurePosixPath(member.name)
                        if path.is_absolute() or ".." in path.parts or "\\" in member.name:
                            raise ValueError("Unsafe archive path in notice input")
                        name = path.name.lower()
                        is_notice = (bool(re.match(r"^(licen[cs]e|copying|copyright|notice)([._-].*|[0-9]*)$", name))
                                     or any(p.lower() in {"licenses", "licences"} for p in path.parts[:-1])
                                     or name in {"licenses", "licences", "thirdpartynotices.txt", "third-party-notices.txt"}
                                     or name.endswith(("-license", "-license.txt")))
                        is_conda = component["kind"] == "runtime" and "/conda-meta/" in member.name and name.endswith(".json")
                        is_python = component["kind"] == "runtime" and ".dist-info/" in member.name and name == "metadata"
                        if not (is_notice or is_conda or is_python):
                            continue
                        if member.islnk() or member.issym():
                            report["archiveLinks"].append(dict(path=member.name, target=member.linkname))
                            continue
                        # File lists in conda metadata can exceed the notice
                        # size limit (Git for Windows is about 2.6 MiB).
                        limit = 16 << 20 if is_conda else 2 << 20
                        if not member.isfile():
                            continue
                        if member.size > limit:
                            raise ValueError(f"Oversized selected metadata/notice: {member.name}")
                        data = stream.extractfile(member).read()
                        if is_notice:
                            if str(path) in seen_notices:
                                raise ValueError("Duplicate notice path")
                            seen_notices.add(str(path))
                            info = zipfile.ZipInfo(member.name, date_time=(1980, 1, 1, 0, 0, 0))
                            info.external_attr = 0o644 << 16
                            info.compress_type = zipfile.ZIP_DEFLATED
                            notices.writestr(info, data)
                            report["licenseFiles"].append(dict(path=member.name, sha256=hashlib.sha256(data).hexdigest(), bytes=len(data)))
                        if is_conda:
                            metadata = json.loads(data)
                            report["condaPackages"].append({key: metadata.get(key) for key in ["name", "version", "build", "license", "url", "sha256"]})
                        if is_python:
                            metadata = BytesParser().parsebytes(data)
                            report["pythonDistributions"].append({key: metadata.get(key) for key in ["Name", "Version", "License", "License-Expression", "Home-page"]})
        for key in ["condaPackages", "pythonDistributions", "licenseFiles", "archiveLinks"]:
            report[key].sort(key=lambda item: json.dumps(item, sort_keys=True))
        report_file.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    except BaseException:
        notices_file.unlink(missing_ok=True)
        report_file.unlink(missing_ok=True)
        raise
    return report_file, notices_file


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    for file in collect(args.folder):
        print(file)
