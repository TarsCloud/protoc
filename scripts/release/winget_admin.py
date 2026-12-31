"""Request one executable metadata review per verified tarsc submission."""
import argparse
import json
import os
import re
import subprocess

from winget_review import (PULLS, REPO, UPSTREAM, api, last_status, pages, records,
                           summary, version_from_pr)

ERROR = "Validation-Executable-Error"
MARKER = "<!-- tarsc-executable-review-v1 -->"
REFERENCE = "https://github.com/microsoft/winget-pkgs/pull/510053#issuecomment-7860652092"
WORKER_TAG = "v-winget-review-1"


def eligible(pr):
    labels = {item["name"] for item in pr["labels"]}
    return (pr["state"] == "open" and not pr["draft"] and ERROR in labels
            and "Validation-Completed" not in labels
            and pr["user"]["login"] == "ruanshudong"
            and (pr["head"]["repo"] or {}).get("full_name") == "ruanshudong/winget-pkgs"
            and pr["changed_files"] == 3)


def handled(number):
    for comment in pages(f"repos/{UPSTREAM}/issues/{number}/comments"):
        body = (comment["body"] or "").lower()
        if MARKER in body or "installationmetadata exe add tarsc.exe" in body:
            return True
        if comment["user"]["login"] in ("ruanshudong", "denelon", "stephengillie") and (
                ERROR.lower() in body or "tarsc.exe --version" in body or "#510053" in body):
            return True
    return False


def candidates():
    for record, version, number in records():
        if tuple(map(int, version.split("."))) < (1, 1, 6):
            continue
        if last_status(record).get("state") in ("success", "inactive"):
            continue
        pr = api(f"{PULLS}/{number}")
        if eligible(pr) and version_from_pr(number) == version and not handled(number):
            yield version, number, pr["head"]["sha"]


def evidence(version):
    runs = api(f"{REPO}/actions/runs?branch=v{version}&per_page=50")["workflow_runs"]
    for run in runs:
        if run["path"] not in (".github/workflows/channels.yml", ".github/workflows/compat.yml"):
            continue
        jobs = api(f"{REPO}/actions/runs/{run['id']}/jobs?per_page=100")["jobs"]
        links = {}
        for job in jobs:
            match = re.fullmatch(r"verify-winget / install \(windows-[^,]+, (x64|arm64)\)", job["name"])
            if match and job["conclusion"] == "success":
                links[match[1]] = f"https://github.com/TarsCloud/protoc/actions/runs/{run['id']}/job/{job['id']}"
        if len(links) == 2:
            return links
    raise RuntimeError(f"No verified x64 and ARM64 job pair for {version}")


def request(version, number, sha):
    links = evidence(version)
    body = f"""Hi @denelon, could you please review the `{ERROR}` label on TarsCloud.Tarsc {version}?
This portable CLI supports `tarsc.exe --version`. Could you apply the same executable
metadata as in [1.1.2]({REFERENCE}) and rerun validation if appropriate?

Our native install, execution and uninstall checks passed on [Windows x64]({links['x64']})
and [Windows ARM64]({links['arm64']}). Thank you!

{MARKER}"""
    pr = api(f"{PULLS}/{number}")
    if not eligible(pr) or pr["head"]["sha"] != sha or handled(number):
        return
    result = subprocess.check_output(
        ["gh", "api", f"repos/{UPSTREAM}/issues/{number}/comments", "--method", "POST", "--input", "-"],
        input=json.dumps({"body": body}), text=True, timeout=60,
        env=dict(os.environ, GH_TOKEN=os.environ["WINGET_TOKEN"]))
    summary(f"[WinGet {version} · administrator review requested]({json.loads(result)['html_url']})")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("mode", choices=["dispatch", "comment"])
    mode = parser.parse_args().mode
    if mode == "dispatch":
        if next(candidates(), None):
            subprocess.run(["gh", "workflow", "run", "winget-admin.yml", "--repo", "TarsCloud/protoc",
                            "--ref", WORKER_TAG], check=True, timeout=60)
            summary("Requested the WinGet administrator review workflow.")
        else:
            summary("No new executable review requests needed.")
    else:
        if os.environ["GITHUB_REF"] != "refs/tags/" + WORKER_TAG or not os.getenv("WINGET_TOKEN"):
            raise SystemExit("Expected the pinned worker tag and WINGET_TOKEN")
        for submission in candidates():
            request(*submission)
        summary("WinGet executable review check complete.")
