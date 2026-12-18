"""Mirror the signed GitHub release to the dedicated tarsc Maven repository."""
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

from packages import verify

REPO = "https://maven.cnb.cool/tarsyun/tarsc/-/packages/"


def deploy(directory, tag, public_key):
    lock = directory / "tarsc.lock"
    # SubjectPublicKeyInfo header for a raw Ed25519 public key.
    key = directory / "public.der"
    key.write_bytes(bytes.fromhex("302a300506032b6570032100" + public_key))
    subprocess.run(["openssl", "pkeyutl", "-verify", "-pubin", "-keyform", "DER",
                    "-inkey", key, "-rawin", "-in", lock, "-sigfile", directory / "tarsc.lock.sig"],
                   check=True)
    spec = json.loads(lock.read_bytes())
    if tag != "v" + spec["version"]:
        raise ValueError("release tag and signed lock disagree")
    verify(directory, spec)
    hosts = sorted(spec["platforms"])
    files = [spec["platforms"][host]["file"] for host in hosts]
    settings = directory / "settings.xml"
    settings.write_text("""<settings><servers><server>
      <id>cnb</id><username>cnb</username><password>${env.CNB_MAVEN_TOKEN}</password>
    </server></servers></settings>""")
    subprocess.run([
        "mvn", "-B", "-ntp", "-s", settings,
        "org.apache.maven.plugins:maven-deploy-plugin:3.1.4:deploy-file",
        "-DrepositoryId=cnb", "-Durl=" + REPO, "-DgroupId=tars", "-DartifactId=tarsc",
        "-Dversion=" + spec["version"], "-Dfile=tarsc.lock", "-Dpackaging=lock",
        "-Dfiles=" + ",".join(files + ["tarsc.lock.sig"]),
        "-Dclassifiers=" + ",".join(hosts + ["signature"]),
        "-Dtypes=" + ",".join(["zip"] * len(hosts) + ["sig"]),
    ], cwd=directory, check=True)


def main():
    tag = os.environ["GITHUB_REF_NAME"]
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        raise ValueError("expected a stable version tag")
    if not os.getenv("CNB_MAVEN_TOKEN"):
        if os.getenv("GITHUB_EVENT_NAME") == "push":
            print("::warning::CNB_MAVEN_TOKEN missing, skipping CNB Maven mirror")
            return
        raise ValueError("CNB_MAVEN_TOKEN required")
    gh = ["gh", "release"]
    state = subprocess.check_output(gh + ["view", tag, "--json", "isDraft,isPrerelease"])
    if any(json.loads(state).values()):
        raise ValueError("expected a published stable release")
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run(gh + ["download", tag, "-D", tmp, "-p", "tarsc.lock",
                             "-p", "tarsc.lock.sig", "-p", f"tarsc-{tag}-*.zip"], check=True)
        deploy(Path(tmp), tag, os.environ["TARSC_PUBLIC_KEY"])


if __name__ == "__main__":
    main()
