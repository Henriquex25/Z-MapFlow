#!/usr/bin/env python3
"""Run Wails with native package metadata derived from the central VERSION file."""
import json
import subprocess
import sys
from project_version import ROOT, current_version, numeric_version


def run(args):
    version = current_version()
    if args == ["--version"]:
        print(version)
        return 0
    config = ROOT / "wails.json"
    original = config.read_text()
    data = json.loads(original)
    native_version = numeric_version(version)
    data.setdefault("info", {})["productVersion"] = native_version
    generated = json.dumps(data, ensure_ascii=False, indent=2) + "\n"
    installer_version = ROOT / "build/windows/installer/generated-version.nsh"
    if installer_version.is_symlink():
        raise ValueError("Generated installer version must not be a symlink")
    prior_installer_version = installer_version.read_bytes() if installer_version.exists() else None
    generated_installer = f'!define ZMAPFLOW_DISPLAY_VERSION "{version}"\n'.encode("utf-8")
    try:
        config.write_text(generated)
        installer_version.parent.mkdir(parents=True, exist_ok=True)
        installer_version.write_bytes(generated_installer)
        return subprocess.call(["wails", *args], cwd=ROOT)
    finally:
        if installer_version.is_file() and not installer_version.is_symlink() and installer_version.read_bytes() == generated_installer:
            if prior_installer_version is None:
                installer_version.unlink()
            else:
                installer_version.write_bytes(prior_installer_version)
        # Preserve concurrent edits instead of overwriting a user's configuration.
        current = config.read_text()
        if current == generated:
            config.write_text(original)
        else:
            changed = json.loads(current)
            if changed.get("info", {}).get("productVersion") == native_version:
                changed["info"].pop("productVersion", None)
                config.write_text(json.dumps(changed, ensure_ascii=False, indent=2) + "\n")


if __name__ == "__main__":
    raise SystemExit(run(sys.argv[1:] or ["build"]))
