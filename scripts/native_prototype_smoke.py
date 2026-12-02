#!/usr/bin/env python3
"""Run the Linux consumer in an offline, read-only Ubuntu test fixture.

Docker provides the bare test OS only; the native provider cannot access its
daemon and does not use it for the build. First run the consumer on the host too.
"""
import argparse
import os
from pathlib import Path
import platform
import subprocess
import uuid


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle", type=Path, required=True)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--work", type=Path, required=True)
    parser.add_argument("--variant", default="nice_nano_v2_dongle")
    parser.add_argument("--status-sync", action="store_true")
    parser.add_argument("--image", default="ubuntu:22.04")
    args = parser.parse_args()
    if platform.system() != "Linux":
        parser.error("this bare-OS smoke fixture currently supports Linux only")
    root = args.work.resolve()
    for path in [root, root / "cache", root / "output"]:
        path.mkdir(mode=0o700, parents=True, exist_ok=True)
    name = "zmapflow-native-clean-" + uuid.uuid4().hex[:12]
    (root / "container-name.txt").write_text(name + "\n")
    command = ["docker", "run", "--rm", "--name", name,
               "--user", f"{os.getuid()}:{os.getgid()}", "--network", "none",
               "--read-only", "--cpus", "2", "--memory", "2g", "--pids-limit", "256",
               "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
               "--tmpfs", "/tmp:rw,nosuid,nodev,size=64m"]
    for source, destination, readonly in [
        (args.bundle.resolve(), "/bundle", True),
        (args.binary.resolve(), "/probe", True),
        (root / "cache", "/native-cache", False),
        (root / "output", "/work João", False),
    ]:
        if "," in str(source):
            parser.error("Docker smoke bind paths cannot contain commas")
        command += ["--mount", f"type=bind,src={source},dst={destination}" + (",readonly" if readonly else "")]
    # Assert absence by absolute path, independent of any PATH restriction.
    shell = ('for tool in /usr/bin/python3 /usr/bin/git /usr/bin/cmake /usr/bin/ninja /usr/bin/gcc; '
             'do if [ -e "$tool" ]; then echo "Unexpected system tool: $tool" >&2; exit 1; fi; '
             'done; exec /probe "$@"')
    command += [args.image, "/bin/sh", "-c", shell, "clean-probe", "--bundle", "/bundle",
                "--work", "/work João", "--cache", "/native-cache", "--variant", args.variant]
    if args.status_sync:
        command.append("--status-sync")
    print("Bare-OS fixture:", name, args.image, flush=True)
    try:
        return subprocess.run(command).returncode
    finally:
        # Also clean up if the launcher is interrupted; never touch other containers.
        subprocess.run(["docker", "rm", "--force", name], stdout=subprocess.DEVNULL,
                       stderr=subprocess.DEVNULL, timeout=30)


if __name__ == "__main__":
    raise SystemExit(main())
