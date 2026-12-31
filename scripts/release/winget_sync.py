"""Fast-forward the WinGet submission fork before running wingetcreate."""
import subprocess
import time

UPSTREAM = "microsoft/winget-pkgs"
FORK = "ruanshudong/winget-pkgs"


def check_workflow_scope():
    response = subprocess.check_output(
        ["gh", "api", "--include", "user", "--silent"], text=True, timeout=45)
    for line in response.splitlines():
        name, _, value = line.partition(":")
        if name.lower() == "x-oauth-scopes":
            if "workflow" in {scope.strip() for scope in value.split(",")}:
                print("WINGET_TOKEN has workflow scope.")
            else:
                print("::warning::WINGET_TOKEN lacks workflow scope. Upstream workflow changes may block sync.")
            return
    print("::warning::GitHub did not report OAuth scopes for WINGET_TOKEN.")


def head(repo):
    return subprocess.check_output(
        ["gh", "api", f"repos/{repo}/git/ref/heads/master", "--jq", ".object.sha"],
        text=True, timeout=45).strip()


def sync():
    for attempt in range(3):
        target = head(UPSTREAM)
        if head(FORK) == target:
            print(f"{FORK}/master is current at {target}")
            return
        print(f"Fast-forwarding {FORK}/master to {target}", flush=True)
        # A non-forced ref update rejects divergent history even if the fork
        # changes between the read and the write. Never touch PR branches.
        subprocess.run(["gh", "api", "--method", "PATCH",
                        f"repos/{FORK}/git/refs/heads/master",
                        "-f", f"sha={target}", "-F", "force=false", "--silent"],
                       check=True, timeout=45)
        time.sleep(2 ** attempt)
    if head(FORK) != head(UPSTREAM):
        raise SystemExit("WinGet fork is still behind after three updates. Retry the channel.")


if __name__ == "__main__":
    try:
        check_workflow_scope()
        sync()
    except (subprocess.CalledProcessError, subprocess.TimeoutExpired) as error:
        raise SystemExit(f"::error::WinGet fork sync failed. Check fork divergence and token "
                         f"write access, including workflow changes. No force push. {error}")
