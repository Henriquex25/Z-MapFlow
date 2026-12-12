#!/usr/bin/env python3
"""Gate manual draft builds on successful push CI for the exact main commit."""
import json
import os
from pathlib import Path
import re
import subprocess
from urllib.parse import urlencode

from project_version import current_version


def experimental_release():
    value = os.environ.get("RELEASE_PRERELEASE", "false")
    if value not in {"true", "false"}:
        raise ValueError("RELEASE_PRERELEASE must be true or false")
    return value == "true"


def release_context():
    ref = os.environ.get("GITHUB_REF", "")
    if experimental_release():
        if not re.fullmatch(r"refs/heads/[A-Za-z0-9_./-]+", ref) or ref == "refs/heads/main":
            raise ValueError("Build experimental prereleases from a feature branch")
    elif ref != "refs/heads/main":
        raise ValueError("Run release drafts from main after its CI has passed")
    repository = os.environ.get("GITHUB_REPOSITORY", "")
    sha = os.environ.get("GITHUB_SHA", "")
    if not re.fullmatch(r"[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+", repository):
        raise ValueError("Invalid GitHub repository")
    if not re.fullmatch(r"[0-9a-f]{40}", sha):
        raise ValueError("Invalid release commit SHA")
    return repository, sha


def require_ci(repository, sha):
    experimental = experimental_release()
    branch = os.environ.get("GITHUB_REF", "").removeprefix("refs/heads/") if experimental else "main"
    parameters = {"head_sha": sha, "branch": branch, "status": "success", "per_page": 100}
    if not experimental:
        parameters["event"] = "push"
    query = urlencode(parameters)
    response = json.loads(subprocess.check_output([
        "gh", "api", f"repos/{repository}/actions/workflows/ci.yml/runs?{query}",
    ], text=True))
    for run in response["workflow_runs"]:
        if (run.get("head_sha") == sha and run.get("head_branch") == branch
                and run.get("event") in ({"push", "pull_request", "workflow_dispatch"} if experimental else {"push"}) and run.get("status") == "completed"
                and run.get("conclusion") == "success"
                and run.get("head_repository", {}).get("full_name", "").lower() == repository.lower()):
            return
    raise ValueError("Wait for successful CI on this exact trusted branch commit before building a release draft")


def main():
    repository, sha = release_context()
    version = current_version()
    if ("-" in version) != experimental_release():
        raise ValueError("Stable builds require a stable VERSION; experimental builds require -beta.N or -rc.N")
    require_ci(repository, sha)
    if output := os.environ.get("GITHUB_OUTPUT"):
        with Path(output).open("a", encoding="utf-8") as file:
            file.write(f"version={version}\n")
    print(f"Release {version}: successful CI verified for {sha}")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as error:
        raise SystemExit(str(error))
