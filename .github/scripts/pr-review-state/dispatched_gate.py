"""Verify a manual Greptile policy run omitted from GitHub's PR rollup."""

from __future__ import annotations

import json
import subprocess
import sys


WORKFLOW = "greptile-policy-gate.yml"


def missing_gate_status(repo: str, number: int, head: str, base: str) -> str:
    try:
        dispatch = verified_dispatch(repo, number, head, base)
    except (subprocess.CalledProcessError, ValueError, KeyError) as exc:
        print(f"Could not verify policy dispatch: {exc}", file=sys.stderr)
        return "missing"
    if dispatch is None:
        return "missing"
    print(f"Verified Greptile policy gate: https://github.com/{repo}/actions/runs/{dispatch}")
    return "pass"


def fetch(path: str) -> str:
    args = ["gh", "api", path]
    # Actions colors command echoes. Parse the captured log without printing it.
    if path.endswith("/logs") and "--allow-escape-sequences" in subprocess.check_output(
        ["gh", "api", "--help"], text=True
    ):
        args.append("--allow-escape-sequences")
    return subprocess.check_output(args, text=True)


def verified_dispatch(repo: str, number: int, head: str, base: str) -> int | None:
    """Return the run ID only when the same gate evaluated this PR and head."""
    root = f"repos/{repo}"
    actions = f"{root}/actions"
    runs = json.loads(fetch(
        f"{actions}/workflows/{WORKFLOW}/runs?event=workflow_dispatch&head_sha={head}&per_page=1"
    ))["workflow_runs"]
    if not runs:
        return None
    run = runs[0]
    path = f".github/workflows/{WORKFLOW}"
    if (run["head_sha"] != head or run["path"] != path or run["event"] != "workflow_dispatch"
            or run["status"] != "completed" or run["conclusion"] != "success"):
        return None

    # A branch dispatch runs that branch's workflow. Require the trusted
    # base version, even if the branch's job has the expected name.
    def blob(ref: str) -> str:
        return json.loads(fetch(f"{root}/contents/{path}?ref={ref}"))["sha"]

    if blob(base) != blob(head):
        return None
    jobs = json.loads(fetch(f"{actions}/runs/{run['id']}/jobs"))["jobs"]
    if len(jobs) != 1 or jobs[0]["name"] != "Greptile policy gate" or jobs[0]["conclusion"] != "success":
        return None

    # The dispatch input can name a different PR than the run's branch.
    # Match the exact output line after the Actions timestamp.
    log = fetch(f"{actions}/jobs/{jobs[0]['id']}/logs")
    expected = f"Evaluating PR #{number} at {head}"
    if any(line.partition(" ")[2] == expected for line in log.splitlines()):
        return run["id"]
    return None
