"""Track WinGet submissions in GitHub Deployments, one record per PR."""
import argparse
from datetime import datetime, timedelta, timezone
import json
import os
import re
import subprocess
import sys
from urllib.parse import urlencode

PROJECT = "TarsCloud/protoc"
UPSTREAM = "microsoft/winget-pkgs"
REPO = f"repos/{PROJECT}"
PULLS = f"repos/{UPSTREAM}/pulls"
CATALOG = "winget-catalog"
TASK = "winget-review"
VERSION = r"[0-9]+\.[0-9]+\.[0-9]+"
BOT = "github-actions[bot]"
LABELS = {
    "Needs-Author-Feedback": "请在微软 PR 中回复审核者，并按要求修改清单。该标签出现后 10 天内未处理，PR 可能被关闭。",
    "Needs-CLA": "请提交账号的持有人按 PR 中的提示完成贡献者协议。",
    "Changes-Requested": "请逐项处理审核者的修改意见，并在原 PR 上更新。",
    "Blocking-Issue": "请查看微软 PR 的阻塞标签和机器人诊断，修复后申请复查。",
    "Error-Hash-Mismatch": "核对 InstallerSha256 与已发布 ZIP 的 SHA-256，修正清单，保留已发布资产。",
    "Error-Installer-Availability": "检查 GitHub Release 是否公开，以及下载地址是否能直接访问对应架构的 ZIP。",
    "Manifest-Validation-Error": "下载 winget.zip，解压后运行 winget validate，并按错误位置修正清单。",
    "Validation-Defender-Error": "检查 Defender 报告。确认误报后向微软提交样本复核。",
    "Author-Not-Authorized": "请按 PR 提示确认提交账号是否获准更新该软件包。",
    "Author-Not-Verified": "请按微软要求验证提交账号。",
    "Package-Metadata-Invalid": "请检查发布者、许可证和软件包元数据。",
    "Validation-Hash-Verification-Failed": "重新核对各架构安装包 URL 与 SHA-256。",
    "Validation-404-Error": "检查对应版本和架构的 Release 下载链接。",
    "Validation-Submission-Failed": "请查看微软校验日志并在原 PR 上修复。",
    "Validation-Submission-Expired": "请先确认旧 PR 状态，再决定是否重新提交。",
    "Validation-Merge-Conflict": "请在原 PR 分支上解决与微软仓库的合并冲突。",
    "Validation-Executable-Error": "请查看微软 PR 的可执行文件验证日志，核对对应架构的 ZIP、清单中的路径和 tarsc.exe。",
    "Validation-Error": "请查看校验日志并按失败项修复。",
    "Installation-Validation-Error": "请在干净的 Windows 环境测试 ZIP 内的 tarsc.exe 和命令别名。",
    "Installation-Verification-Error": "请核对安装路径及 tarsc --version 的实际输出。",
}


def api(path, **body):
    cmd = ["gh", "api", path]
    if body:
        cmd += ["--method", body.pop("_method", "POST"), "--input", "-"]
    result = subprocess.run(cmd, input=json.dumps(body) if body else None, text=True,
                            stdout=subprocess.PIPE, check=True, timeout=60)
    return json.loads(result.stdout)


def pages(path, **params):
    for page in range(1, 1001):
        batch = api(path + "?" + urlencode(dict(params, per_page=100, page=page)))
        yield from batch
        if len(batch) < 100:
            return
    raise RuntimeError("GitHub pagination limit reached")


def summary(line):
    print(line)
    if os.getenv("GITHUB_STEP_SUMMARY"):
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as f:
            print(line + "\n", file=f)


def url(number):
    return f"https://github.com/{UPSTREAM}/pull/{number}"


def version_from_pr(number):
    if number <= 0:
        raise ValueError("Invalid PR number")
    files = api(f"{PULLS}/{number}/files?per_page=10")
    versions = set()
    for file in files:
        match = re.fullmatch(rf"manifests/t/TarsCloud/Tarsc/({VERSION})/TarsCloud\.Tarsc(?:\.[\w.-]+)?\.yaml",
                             file["filename"], re.I)
        if not match or file["status"] == "removed":
            raise ValueError("PR is not a tarsc manifest submission")
        versions.add(match[1])
    if len(versions) != 1 or len(files) >= 10:
        raise ValueError("Expected a single tarsc version")
    return versions.pop()


def records():
    for dep in pages(f"{REPO}/deployments", task=TASK, environment=CATALOG):
        data = dep["payload"]
        if isinstance(data, str):
            data = json.loads(data)
        if (dep["creator"]["login"] == BOT and isinstance(data, dict)
                and re.fullmatch(VERSION, str(data.get("version", "")))
                and isinstance(data.get("pr"), int) and data["pr"] > 0):
            yield dep["id"], data["version"], data["pr"]


def last_status(record):
    rows = api(f"{REPO}/deployments/{record}/statuses?per_page=1")
    return rows[0] if rows else {}


def status(record, number, previous, state, description):
    if (previous.get("state"), previous.get("description")) != (state, description):
        api(f"{REPO}/deployments/{record}/statuses", state=state, description=description,
            log_url=url(number), auto_inactive=False)


def register(number, expected=None):
    version = version_from_pr(number)
    if expected and version != expected:
        raise ValueError("PR and release versions differ")
    record = next((ident for ident, _, pr in records() if pr == number), None)
    if record is None:
        dep = api(f"{REPO}/deployments", ref=f"v{version}", task=TASK, environment=CATALOG,
                  description=f"TarsCloud.Tarsc {version} / winget-pkgs#{number}",
                  payload={"version": version, "pr": number}, auto_merge=False,
                  production_environment=False, required_contexts=[])
        record = dep["id"]
    previous = last_status(record)
    if previous.get("state") != "success":
        status(record, number, previous, "pending", "Awaiting WinGet review")
    summary(f"WinGet v{version} · [PR #{number}]({url(number)}) · deployment {record}")


def issue(version, message=None, *, waiting=False):
    marker = f"<!-- winget-review:tarsc:{version} -->"
    current = next((item for item in pages(f"{REPO}/issues", state="all", creator=BOT)
                    if "pull_request" not in item and item["user"]["login"] == BOT
                    and (item.get("body") or "").startswith(marker)), None)
    if message is None:
        if current and current["state"] == "open":
            api(f"{REPO}/issues/{current['number']}", _method="PATCH", state="closed",
                state_reason="completed")
        return
    release = f"https://github.com/{PROJECT}/releases/tag/v{version}"
    body = f"{marker}\n[GitHub Release v{version}]({release})\n\n{message}"
    if waiting and (not current or current["state"] != "open"):
        return
    phase = "等待审核" if waiting else "需要处理"
    title = f"[WinGet] tarsc {version} {phase}"
    if not current:
        current = api(f"{REPO}/issues", title=title, body=body)
    elif current["body"] != body or current.get("title") != title:
        api(f"{REPO}/issues/{current['number']}", _method="PATCH", title=title, body=body, state="open")
    summary(f"[跟踪 Issue #{current['number']}]({current['html_url']})")


def cla_status(pr):
    # Labels and checks are updated independently. Only trust Microsoft's
    # latest check on the current head, including when the label is absent.
    sha = pr.get("head", {}).get("sha", "")
    if not re.fullmatch(r"[0-9a-f]{40}", sha):
        return "unknown"
    runs = api(f"repos/{UPSTREAM}/commits/{sha}/check-runs?check_name=license%2Fcla")
    trusted = (run for run in runs["check_runs"]
               if (run.get("app") or {}).get("slug") == "microsoft-github-policy-service")
    run = max(trusted, key=lambda item: item.get("id", 0), default={})
    if run.get("conclusion") == "success":
        return "passed"
    if (run.get("output") or {}).get("title") == "Contributor License Agreement is not agreed yet.":
        return "unsigned"
    return "unknown"


def problems(labels):
    reasons = []
    for label in sorted(labels):
        if label in LABELS:
            reasons.append(f"- `{label}` — {LABELS[label]}")
        elif re.fullmatch(r"(?:Error-[\w-]+|[\w-]+-Error|Blocked-[\w-]+|Validation-[\w-]+-Failed)", label):
            if not label.startswith(("Waived-", "Internal-")):
                reasons.append(f"- `{label}` — 请查看微软校验日志，修复对应清单或安装包问题。")
    return "\n".join(reasons)


def check(record, version, number, catalog=False):
    previous = last_status(record)
    if previous.get("state") in ("success", "inactive") or (
            catalog and previous.get("state") != "in_progress"):
        return False
    heading = f"[WinGet v{version} · PR #{number}]({url(number)})"
    pr = api(f"{PULLS}/{number}")
    if pr["merged_at"]:
        if not catalog:
            summary(heading + " · 已合并，等待验证指定版本")
            status(record, number, previous, "in_progress", "Merged, verifying catalog")
            return True
        result = subprocess.run(["winget", "show", "--id", "TarsCloud.Tarsc", "--exact",
                                 "--version", version, "--source", "winget",
                                 "--accept-source-agreements", "--disable-interactivity"],
                                timeout=120)
        if result.returncode == 0:
            issue(version)
            status(record, number, previous, "success", "Exact version available in WinGet")
            summary(heading + " · 已收录，停止跟踪")
        else:
            merged = datetime.fromisoformat(pr["merged_at"].replace("Z", "+00:00"))
            if datetime.now(timezone.utc) - merged >= timedelta(hours=24):
                issue(version, heading + "\n\n合并满 24 小时后仍无法查到对应版本。请检查 WinGet 源同步和查询日志，"
                      f"运行 `winget show --id TarsCloud.Tarsc -e --version {version} --source winget` 复核。")
            summary(heading + " · 尚未验证收录，下轮重试")
        return False
    labels = {label["name"] for label in pr["labels"]}
    needs_cla = "Needs-CLA" in labels
    labels.discard("Needs-CLA")
    cla = cla_status(pr) if pr["state"] == "open" else "unknown"
    note = ""
    if cla == "unsigned":
        labels.add("Needs-CLA")
    elif cla == "passed":
        note = "CLA 已通过"
        if needs_cla:
            note += "，等待微软维护者移除残留的 Needs-CLA 标签，无需重复签署"
    elif needs_cla:
        note = "存在 Needs-CLA 标签，等待确认微软 license/cla 检查结果"
    reasons = problems(labels)
    if pr["state"] == "closed":
        issue(version, heading + "\n\nPR 已关闭但未合并。请查看关闭原因，修复后重新提交或重新打开并登记原 PR。\n\n" + reasons)
        status(record, number, previous, "inactive", "Closed without merge")
        summary(heading + " · 未合并关闭")
    elif reasons:
        issue(version, heading + (" · " + note if note else "") + "\n\n" + reasons)
        status(record, number, previous, "error", "WinGet review needs attention")
        summary(heading + " · 审核异常" + (" · " + note if note else ""))
    else:
        phase, title = "Awaiting WinGet review", "等待微软审核"
        if needs_cla:
            phase = "CLA passed, awaiting label removal" if cla == "passed" else "Awaiting CLA check"
            title = note
        else:
            if labels & {"Moderator-Approved", "Merge-Ready"}:
                phase, title = "Approved, awaiting merge", "已批准，等待合并"
            elif "Validation-Completed" in labels:
                phase, title = "Validated, awaiting moderator review", "验证通过，等待微软人工审核"
            elif labels & {"Needs-Attention", "Needs-Manual-Review", "Needs-Review"}:
                phase, title = "Waiting for manual review", "等待微软人工审核"
            elif "Azure-Pipeline-Passed" in labels:
                phase, title = "Checks passed, awaiting approval", "自动检查通过，等待批准"
            if note:
                phase, title = "CLA passed · " + phase, note + " · " + title
        # Clear obsolete instructions in existing alerts without opening new ones.
        issue(version, heading + " · " + title, waiting=True)
        status(record, number, previous, "pending", phase)
        summary(heading + " · " + title)
    return False


def poll(catalog=False):
    pending, errors = False, []
    for record, version, number in records():
        try:
            pending |= check(record, version, number, catalog)
        except Exception as exc:
            errors.append(f"PR #{number}: {exc}")
    if not catalog and os.getenv("GITHUB_OUTPUT"):
        with open(os.environ["GITHUB_OUTPUT"], "a") as f:
            print(f"catalog={str(pending).lower()}", file=f)
    if errors:
        raise RuntimeError("\n".join(errors))


def submitted(version, number):
    run = f"https://github.com/{PROJECT}/actions/runs/{int(os.environ['GITHUB_RUN_ID'])}"
    if number:
        try:
            register(number, version)
        except Exception:
            issue(version, f"[提交日志]({run}) · [PR #{number}]({url(number)})\n\n"
                  "PR 已返回，但登记失败。检查清单路径、版本与 GitHub 权限后，使用跟踪工作流补登记，勿重复提交。")
            raise
    else:
        issue(version, f"[WinGet 提交日志]({run})\n\n提交失败或未识别 PR 链接。检查令牌和提交日志。"
              "若微软仓库中已有 PR，请手动登记其编号，避免重复提交。")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["submit", "poll", "catalog"])
    parser.add_argument("--pr", type=int)
    args = parser.parse_args()
    if os.environ["GITHUB_REPOSITORY"].lower() != PROJECT.lower():
        sys.exit("Unexpected repository")
    if args.action == "submit":
        version = os.environ["GITHUB_REF_NAME"].removeprefix("v")
        if not re.fullmatch(VERSION, version):
            sys.exit("Invalid version")
        submitted(version, args.pr)
    else:
        if args.pr:
            register(args.pr)
        poll(args.action == "catalog")
