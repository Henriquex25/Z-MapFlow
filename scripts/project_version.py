"""Read the application's single version source. No other file owns a version."""
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1]
VERSION_FILE = ROOT / "VERSION"
VERSION_PATTERN = r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-(?:beta|rc)\.[1-9][0-9]*)?"


def validate_version(value):
    if not re.fullmatch(VERSION_PATTERN, value):
        raise ValueError("VERSION must contain MAJOR.MINOR.PATCH, optionally followed by -beta.N or -rc.N")
    return value


def numeric_version(value):
    return validate_version(value).split("-", 1)[0]

def current_version():
    if VERSION_FILE.is_symlink() or not VERSION_FILE.is_file() or VERSION_FILE.stat().st_size > 64:
        raise ValueError("VERSION must be a regular file of at most 64 bytes")
    value = VERSION_FILE.read_text().strip()
    return validate_version(value)

if __name__ == "__main__":
    print(current_version())
