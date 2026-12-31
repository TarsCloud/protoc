"""Select the TarsDocs checkout before any handbook job runs."""
import json
import os
import re

# Changes to the SDK runner's executable inputs require review in this repo.
SDK_REVISIONS = {
    "v1.1.0": "61b87e4b09a6cc628fbd81fb840540fcb019a48b",
    "v1.1.1": "efb794beada792f9aea64a80761229375a49ac97",
    "v1.1.2": "da24889383143358e2c061d8c78896dc8a8e4ef7",
    "v1.1.5": "5f6acfccd53adf7e179be4d5e2e67da60b5ee9d7",
    "v1.1.6": "5f6acfccd53adf7e179be4d5e2e67da60b5ee9d7",
    "v1.1.7": "5f6acfccd53adf7e179be4d5e2e67da60b5ee9d7",
}
SCHEDULED_RELEASE = "v1.1.7"


def resolve(env):
    event = env["GITHUB_EVENT_NAME"]
    if event == "schedule":
        ref = SDK_REVISIONS[SCHEDULED_RELEASE]
    elif event == "push":
        tag = env["GITHUB_REF_NAME"]
        ref = json.loads(env["RELEASE_REFS"] or "{}").get(tag, "")
        if not ref or SDK_REVISIONS.get(tag) != ref:
            raise ValueError("TARS_DOCS_RELEASES must match the reviewed SDK revision for this tag")
    elif event == "repository_dispatch":
        ref = env["DISPATCH_SHA"]
    elif event in ("workflow_dispatch", "pull_request"):
        ref = env["MANUAL_REF"] or env["DOCS_REF"] or "master"
        if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_./-]*", ref):
            raise ValueError("Invalid TarsDocs ref")
        return ref
    else:
        raise ValueError("Unexpected handbook event")
    if not re.fullmatch("[0-9a-fA-F]{40}", ref):
        raise ValueError("Expected a full TarsDocs SHA")
    return ref


if __name__ == "__main__":
    revision = resolve(os.environ)
    with open(os.environ["GITHUB_OUTPUT"], "a") as out:
        print("ref=" + revision, file=out)
