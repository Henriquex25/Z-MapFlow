#!/usr/bin/env python3
"""Verify retained native environments and assemble a private release candidate.

Never publishes a release or changes app pins. Activation is a separate,
read-only network check that writes a proposed registry for review.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
from urllib.parse import urlparse
from urllib.request import Request, urlopen
import zipfile

from native_distribution import sha

REPOSITORY = "Henriquex25/Z-MapFlow"


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def flat_name(value):
    if not isinstance(value, str) or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]*", value):
        raise ValueError(f"Invalid asset name: {value!r}")
    return value


def checked_file(folder, name, digest, size=None):
    file = folder / flat_name(name)
    if file.is_symlink() or not file.is_file() or (size is not None and file.stat().st_size != size) or sha(file) != digest:
        raise ValueError(f"Missing, corrupt or modified asset: {name}")
    return file


def candidate(folder, registry, entry=None):
    if entry is None:
        entry = read_json(folder / "registry-entry.json")
    if entry not in registry:
        raise ValueError("Candidate does not match the app's reviewed registry")
    source = urlparse(entry["source"]["url"])
    prefix = f"/{REPOSITORY}/releases/download/"
    if source.scheme != "https" or source.netloc != "github.com" or not source.path.startswith(prefix) or source.query or source.fragment:
        raise ValueError("Unexpected native release URL")
    parts = source.path.removeprefix(prefix).split("/")
    if len(parts) != 2 or not re.fullmatch(r"native-env-[A-Za-z0-9_.-]+", parts[0]):
        raise ValueError("Native releases require a separate native-env-* tag")
    tag, name = parts
    if entry["source"]["sha256"] != entry["id"]:
        raise ValueError("Catalog pin does not match environment identity")
    catalog_file = checked_file(folder, name, entry["id"])
    catalog = read_json(catalog_file)
    for key in ["platform", "boards", "zmkRevision"]:
        if entry[key] != catalog[key]:
            raise ValueError(f"Registry/catalog mismatch: {key}")
    if {c["kind"] for c in catalog["components"]} != {"runtime", "sdk", "sources"} or len(catalog["components"]) != 3:
        raise ValueError("Expected exactly three native components")
    assets = [catalog_file]
    for component in catalog["components"]:
        assets.append(checked_file(folder, component["archive"], component["sha256"], component["downloadBytes"]))
    descriptors = {}
    for descriptor in catalog["descriptorFiles"]:
        path = descriptor["path"]
        if path != "bundle.json" and not re.fullmatch(r"provenance/[A-Za-z0-9_.-]+", path):
            raise ValueError("Invalid installed descriptor path")
        file = checked_file(folder, descriptor.get("download", path), descriptor["sha256"], descriptor["bytes"])
        if path in descriptors:
            raise ValueError("Duplicate installed descriptor path")
        descriptors[path] = file
        assets.append(file)
    bundle = read_json(descriptors["bundle.json"])
    digest = hashlib.sha256()
    for name, file in sorted(descriptors.items()):
        if name.startswith("provenance/"):
            digest.update(name.removeprefix("provenance/").encode() + b"\0" + file.read_bytes() + b"\0")
    if digest.hexdigest() != bundle["toolchainId"] or bundle["toolchainId"] != entry["toolchainId"]:
        raise ValueError("Toolchain provenance does not match reviewed identity")
    if sum(c["downloadBytes"] + sum(p["downloadBytes"] for p in c.get("upstream", [])) for c in catalog["components"]) != entry["downloadBytes"] or sum(c["unpackedBytes"] for c in catalog["components"]) != entry["unpackedBytes"]:
        raise ValueError("Registry sizes do not match component metadata")
    return tag, entry, assets


def notice_assets(folder, entry):
    prefix = "native-" + entry["platform"].replace("/", "-")
    files = [folder / flat_name(prefix + suffix) for suffix in ["-components.json", "-notices.zip"]]
    if any(file.is_symlink() or not file.is_file() for file in files):
        raise ValueError("Collect third-party notices/inventory before assembling a release candidate")
    report = read_json(files[0])
    catalog = read_json(folder / entry["source"]["url"].rsplit("/", 1)[-1])
    if report.get("schema") != 1 or report.get("environmentId") != entry["id"] or report.get("platform") != entry["platform"] or report.get("components") != catalog["components"]:
        raise ValueError("Notice inventory does not match the reviewed environment")
    with zipfile.ZipFile(files[1]) as archive:
        expected = {item["path"]: item for item in report["licenseFiles"]}
        names = archive.namelist()
        if len(set(names)) != len(names) or set(names) != expected.keys():
            raise ValueError("Notice archive does not match its inventory")
        for name, item in expected.items():
            if archive.getinfo(name).file_size > 2 << 20:
                raise ValueError("Oversized notice file")
            data = archive.read(name)
            if len(data) != item["bytes"] or hashlib.sha256(data).hexdigest() != item["sha256"]:
                raise ValueError("Notice content does not match its inventory")
    return files


def prepare(folders, registry_file, output, commit, supporting_files=()):
    if output.exists():
        raise ValueError("Use a new release-candidate directory")
    if not re.fullmatch(r"[0-9a-f]{40}", commit):
        raise ValueError("A full reviewed commit SHA is required")
    registry = read_json(registry_file)
    entries, assets, platforms, tags = [], {}, set(), set()
    for folder in folders:
        tag, entry, files = candidate(folder, registry)
        if entry["platform"] in platforms:
            raise ValueError("Duplicate platform candidate")
        platforms.add(entry["platform"])
        tags.add(tag)
        entries.append(entry)
        files.extend(notice_assets(folder, entry))
        for file in files:
            if file.name in assets:
                raise ValueError("Duplicate release asset")
            assets[file.name] = file
    if platforms != {"linux/amd64", "windows/amd64"} or len(tags) != 1:
        raise ValueError("Provide Linux and Windows candidates under one native environment tag")
    supporting = []
    for file in supporting_files:
        if not re.fullmatch(r"native-third-party-[A-Za-z0-9_.-]+", file.name) or file.is_symlink() or not file.is_file() or file.name in assets:
            raise ValueError("Invalid or duplicate third-party review asset")
        supporting.append(dict(name=file.name, sha256=sha(file), bytes=file.stat().st_size))
        assets[file.name] = file
    output.mkdir(parents=True)
    manifest = dict(schema=1, repository=REPOSITORY, tag=tags.pop(), commit=commit,
                    environments=entries, assets=[], supportingAssets=supporting,
                    review={"noticesAndSourcesApproved": False})
    for name, source in sorted(assets.items()):
        # A copy keeps the candidate immutable if a producer later rewrites its
        # files. User/runtime stores are never used as distribution input.
        shutil.copyfile(source, output / name)
        manifest["assets"].append(dict(name=name, sha256=sha(output / name), bytes=source.stat().st_size))
    (output / "native-release-plan.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    (output / "native-environment-checksums.txt").write_text("".join(f'{a["sha256"]}  {a["name"]}\n' for a in manifest["assets"]), encoding="utf-8")
    (output / "REVIEW.md").write_text(
        "# Native environment candidate — private review\n\n"
        "These are compiler packages, not an application update. No release is published by preparation.\n\n"
        "- [ ] Review third-party notices and corresponding source distribution.\n"
        "- [ ] Verify both retained package identities against the app registry and native build results.\n"
        "- [ ] Review the first-download/consent/offline tests on Linux and Windows.\n"
        "- [ ] Publish only as a prerelease, never Latest, after explicit author approval.\n"
        "- [ ] Verify public anonymous access before enabling downloads in the app registry.\n",
        encoding="utf-8")
    return manifest


def verify_plan(folder):
    plan = read_json(folder / "native-release-plan.json")
    if plan.get("schema") != 1 or plan.get("repository") != REPOSITORY or not re.fullmatch(r"native-env-[A-Za-z0-9_.-]+", plan.get("tag", "")):
        raise ValueError("Invalid native release plan")
    if not re.fullmatch(r"[0-9a-f]{40}", plan.get("commit", "")):
        raise ValueError("Invalid reviewed commit")
    expected, platforms = set(), set()
    for entry in plan["environments"]:
        tag, _, files = candidate(folder, plan["environments"], entry)
        if tag != plan["tag"] or entry["platform"] in platforms:
            raise ValueError("Duplicate platform or inconsistent release tag")
        platforms.add(entry["platform"])
        expected.update(file.name for file in files)
        expected.update(file.name for file in notice_assets(folder, entry))
    if platforms != {"linux/amd64", "windows/amd64"}:
        raise ValueError("Release plan requires Linux and Windows")
    support_names = set()
    for asset in plan.get("supportingAssets", []):
        name = asset["name"]
        if not re.fullmatch(r"native-third-party-[A-Za-z0-9_.-]+", name) or name in support_names:
            raise ValueError("Invalid or duplicate third-party review asset")
        support_names.add(name)
        checked_file(folder, name, asset["sha256"], asset["bytes"])
    expected.update(support_names)
    names = [asset["name"] for asset in plan["assets"]]
    if len(set(names)) != len(names) or set(names) != expected:
        raise ValueError("Release plan asset list does not match environments")
    for asset in plan["assets"]:
        checked_file(folder, asset["name"], asset["sha256"], asset["bytes"])
    return plan


def draft(folder):
    plan = verify_plan(folder)
    endpoint = f'repos/{REPOSITORY}/releases/tags/{plan["tag"]}'
    previous = subprocess.run(["gh", "api", endpoint], capture_output=True, text=True)
    release = None
    if previous.returncode == 0:
        release = json.loads(previous.stdout)
    elif "HTTP 404" in previous.stderr:
        # GitHub does not resolve an untagged draft through /releases/tags.
        # Search authenticated release metadata before attempting creation.
        query = '.[] | select(.tag_name == ' + json.dumps(plan["tag"]) + ') | @json'
        listing = subprocess.run(["gh", "api", "--paginate", f"repos/{REPOSITORY}/releases?per_page=100", "--jq", query], capture_output=True, text=True)
        if listing.returncode != 0:
            raise ValueError("Unable to check private drafts; no draft was created")
        matches = [json.loads(line) for line in listing.stdout.splitlines() if line.strip()]
        if len(matches) > 1:
            raise ValueError("Multiple releases use this tag; resolve drafts explicitly")
        if matches:
            release = matches[0]
    else:
        raise ValueError("Unable to check the existing release; no draft was created")
    if release is not None:
        if not release.get("draft") or not release.get("prerelease") or release.get("target_commitish") != plan["commit"]:
            raise ValueError("Refusing to alter an existing published/different release")
    else:
        payload = dict(tag_name=plan["tag"], target_commitish=plan["commit"],
                       name="Integrated compiler packages (experimental)", draft=True,
                       prerelease=True, make_latest="false", body=(folder / "REVIEW.md").read_text(encoding="utf-8"))
        with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", suffix=".json", delete=False) as file:
            json.dump(payload, file)
            payload_file = Path(file.name)
        try:
            release = json.loads(subprocess.check_output(["gh", "api", "--method", "POST", f"repos/{REPOSITORY}/releases", "--input", str(payload_file)], text=True))
        finally:
            payload_file.unlink()
    # No --clobber: even private candidate bytes are never silently replaced.
    existing = {a["name"]: a for a in release.get("assets", [])}
    names = [a["name"] for a in plan["assets"]] + ["native-release-plan.json", "native-environment-checksums.txt", "REVIEW.md"]
    for name in sorted(names):
        file = folder / name
        if file.is_symlink() or not file.is_file():
            raise ValueError(f"Missing regular release file: {name}")
        if file.name in existing:
            if existing[file.name].get("digest") != "sha256:" + sha(file):
                raise ValueError(f"Remote candidate differs or has no verifiable digest: {file.name}")
            continue
        subprocess.run(["gh", "release", "upload", plan["tag"], str(file), "--repo", REPOSITORY], check=True)
    print(f'Private prerelease draft ready: {release["html_url"]}')


def activate(folder, registry_file, output):
    if output.exists() or output.is_symlink():
        raise ValueError("Activation output must be a new review file")
    plan = verify_plan(folder)
    if plan.get("review", {}).get("noticesAndSourcesApproved") is not True:
        raise ValueError("Review notices/source distribution before activation")
    release = json.loads(subprocess.check_output(["gh", "api", f'repos/{REPOSITORY}/releases/tags/{plan["tag"]}'], text=True))
    if release.get("draft") or release.get("prerelease") is not True or release.get("tag_name") != plan["tag"] or release.get("target_commitish") != plan["commit"]:
        raise ValueError("Publish the reviewed environment prerelease before activation")
    assets = {a["name"]: a for a in release["assets"]}
    for asset in plan["assets"]:
        if assets.get(asset["name"], {}).get("digest") != "sha256:" + asset["sha256"]:
            raise ValueError("Published asset digests do not match reviewed candidate")
    registry = read_json(registry_file)
    pins = {entry["id"]: entry for entry in plan["environments"]}
    if not pins.keys() <= {entry["id"] for entry in registry}:
        raise ValueError("Reviewed environment is missing from the app registry")
    for entry in registry:
        if entry["id"] not in pins:
            continue
        current, reviewed = dict(entry), dict(pins[entry["id"]])
        current.pop("published", None)
        reviewed.pop("published", None)
        if current != reviewed:
            raise ValueError("Registry metadata changed after review")
        # urllib sends no GitHub token. A draft/authenticated-only endpoint is
        # not a usable download source for an ordinary desktop installation.
        with urlopen(Request(entry["source"]["url"], headers={"Accept-Encoding": "identity"}), timeout=30) as response:
            data = response.read((1 << 20) + 1)
        if hashlib.sha256(data).hexdigest() != entry["id"]:
            raise ValueError("Anonymous catalog download failed pin verification")
        entry["published"] = True
    output.write_text(json.dumps(registry, indent=2) + "\n", encoding="utf-8")
    print(f"Proposed download-enabled registry: {output}; app source is unchanged")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    prep = commands.add_parser("prepare")
    prep.add_argument("folders", nargs="+", type=Path)
    prep.add_argument("--registry", type=Path, default=Path("internal/compilation/packages.json"))
    prep.add_argument("--output", type=Path, required=True)
    prep.add_argument("--commit", required=True)
    prep.add_argument("--supporting", nargs="*", type=Path, default=[], help="Explicit native-third-party-* review/source assets")
    for name in ["draft", "activate"]:
        sub = commands.add_parser(name)
        sub.add_argument("folder", type=Path)
        if name == "activate":
            sub.add_argument("--registry", type=Path, default=Path("internal/compilation/packages.json"))
            sub.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if args.command == "prepare":
        prepare(args.folders, args.registry, args.output, args.commit, args.supporting)
    elif args.command == "draft":
        draft(args.folder)
    else:
        activate(args.folder, args.registry, args.output)
