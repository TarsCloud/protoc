"""Monitor an explicitly configured group of related WinGet PRs."""
from datetime import datetime, timedelta, timezone
import json
import os
import re
import sys

from winget_review import (BOT, PULLS, REPO, UPSTREAM, VERSION, api, pages,
                           summary, url, version_from_pr)

ISSUES = f"repos/{UPSTREAM}/issues"


def timestamp(value):
    result = datetime.fromisoformat(value.replace("Z", "+00:00"))
    if result.tzinfo is None:
        raise ValueError("Expected an explicit timezone")
    return result


def read_pr(target, owner):
    number = target["pr"]
    version = target["version"]
    if not isinstance(number, int) or number <= 0 or not re.fullmatch(VERSION, version):
        raise ValueError("Invalid WinGet target")
    pr = api(f"{PULLS}/{number}")
    if pr["user"]["login"] != owner or version_from_pr(number) != version:
        raise ValueError(f"Unexpected author or manifest for #{number}")
    sha = pr["head"]["sha"]
    if not re.fullmatch("[0-9a-f]{40}", sha):
        raise ValueError("Invalid PR head")
    comments = list(pages(f"{ISSUES}/{number}/comments"))
    anchor = next(c for c in comments if c["id"] == target["comment"] and c["user"]["login"] == owner)
    events = comments + list(pages(f"{PULLS}/{number}/comments")) + list(pages(f"{PULLS}/{number}/reviews"))
    human = []
    for event in events:
        when = event.get("submitted_at") or event.get("created_at")
        if not when or timestamp(when) <= timestamp(anchor["created_at"]):
            continue
        user = event["user"]
        if user["login"] != owner and user["type"] != "Bot" and not user["login"].endswith("[bot]"):
            human.append(event)
    checks = {}
    runs = []
    for page in range(1, 21):
        batch = api(f"repos/{UPSTREAM}/commits/{sha}/check-runs?per_page=100&page={page}")["check_runs"]
        runs.extend(batch)
        if len(batch) < 100:
            break
    else:
        raise RuntimeError("Incomplete check results")
    for run in sorted(runs, key=lambda row: row["id"]):
        app = (run.get("app") or {}).get("slug")
        if app == "wingetvalidator-prod" or (app == "microsoft-github-policy-service" and run["name"] == "license/cla"):
            checks[run["name"]] = run["conclusion"] or run["status"]
    return dict(number=number, version=version, human=human,
                since=timestamp(anchor["created_at"]), checks=checks,
                labels={label["name"] for label in pr["labels"]},
                state="merged" if pr["merged_at"] else pr["state"], draft=pr["draft"])


def pending(rows, start, now):
    due = []
    for row in rows:
        n = row["number"]
        if row["state"] != "open" or row["draft"] or row["human"]:
            continue
        if any(re.search(rf"(?:#|/pull/){n}\b", event.get("body") or "")
               for other in rows for event in other["human"]):
            continue
        if row["labels"] & {"Moderator-Approved", "Merge-Ready", "Needs-Author-Feedback", "Changes-Requested"}:
            continue
        if now < max(start, row["since"]) + timedelta(hours=24):
            continue
        due.append(n)
    return sorted(due)


def report(rows):
    lines = []
    for row in rows:
        n = row["number"]
        labels = ", ".join(sorted(row["labels"]))
        results = row["checks"]
        checks = [f"通过 {sum(v == 'success' for v in results.values())}/{len(results)} 项"]
        checks.extend(f"{name}={value}" for name, value in sorted(results.items())
                      if value != "success" or name == "license/cla")
        if "Needs-CLA" in row["labels"] and results.get("license/cla") == "success":
            checks.append("CLA 已通过，标签未移除")
        if results.get("08. Installation Validation") == "neutral":
            checks.append("安装验证待复核")
        checks = " · ".join(checks)
        lines.append(f"**[v{row['version']} · #{n}]({url(n)})** · {row['state']}\n\n"
                     f"标签 `{labels}`\n\n检查 `{checks}`")
        for event in row["human"]:
            lines.append(f"- [{event['user']['login']} 的留言或审核]({event['html_url']}) "
                         f"{event.get('state', '')}")
    return "\n\n".join(lines)


def watch(config, preview=False):
    owner = config["owner"]
    if not re.fullmatch(r"[a-zA-Z0-9-]{1,39}", owner):
        raise ValueError("Invalid GitHub owner")
    start = timestamp(config["start"])
    targets = config["targets"]
    if not targets:
        raise ValueError("Missing targets")
    key = "-".join(str(item["pr"]) for item in targets)
    marker = f"<!-- winget-watch:{key} -->"
    reminder = f"<!-- winget-reminder:{key} -->"
    current = next((item for item in pages(f"{REPO}/issues", state="all", creator=BOT)
                    if item["user"]["login"] == BOT and (item["body"] or "").startswith(marker)), None)
    if current and current["state"] == "closed":
        return
    rows = [read_pr(item, owner) for item in targets]
    body = report(rows)
    if preview:
        print(body)
        return
    now = datetime.now(timezone.utc)
    done = all(row["state"] != "open" for row in rows)
    if not current:
        current = api(f"{REPO}/issues", title="[WinGet] 审核进度 " + " / ".join(row["version"] for row in rows),
                      body=f"{marker}\n@{owner} 审核进度有变化时会在此更新。\n\n{body}")
    path = f"{REPO}/issues/{current['number']}"
    history = [c["body"] for c in pages(path + "/comments") if c["user"]["login"] == BOT]
    latest = next((c for c in reversed(history) if c.startswith(marker)), current["body"])
    due = pending(rows, start, now)
    if not latest.replace("\r\n", "\n").endswith("\n\n" + body):
        api(path + "/comments", body=f"{marker}\n@{owner} WinGet 审核进度更新\n\n{body}")
    if due and not any(c.startswith(reminder) for c in history):
        links = "、".join(f"[#{n}]({url(n)})" for n in due)
        api(path + "/comments", body=f"{reminder}\n@{owner} {links} 已等待至少 24 小时，尚未检测到人工回复。"
            "请查看最新状态，酌情在微软 PR 下跟进。此任务不会代发留言。")
    if done:
        api(path, _method="PATCH", state="closed", state_reason="completed")
    summary(current["html_url"])


if __name__ == "__main__":
    if os.environ["GITHUB_REPOSITORY"] != "TarsCloud/protoc":
        sys.exit("Unexpected repository")
    if sys.argv[1:] not in ([], ["--preview"]):
        sys.exit("Expected --preview or no arguments")
    watch(json.loads(os.environ["WINGET_WATCH"]), preview=sys.argv[1:] == ["--preview"])
