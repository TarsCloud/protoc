"""Validate the exact archived manifests using the official, versioned WinGet schemas."""
import json
from pathlib import Path
import sys
import zipfile

import jsonschema
import yaml

from packages import ID, SCHEMA

out = Path(sys.argv[1])
schemas = Path(sys.argv[2])
lock = json.loads((out / "tarsc.lock").read_text())
version = lock["version"]
with zipfile.ZipFile(out / "winget.zip") as z:
    for kind, suffix in [("version", ""), ("defaultLocale", ".locale.en-US"), ("installer", ".installer")]:
        data = yaml.safe_load(z.read(ID + suffix + ".yaml"))
        schema = json.loads((schemas / f"manifest.{kind}.{SCHEMA}.json").read_text(encoding="utf-8-sig"))
        jsonschema.validate(data, schema)
        if data["PackageIdentifier"] != ID or data["PackageVersion"] != version:
            raise ValueError("incorrect WinGet identity")
        if kind == "installer":
            installers = {x["Architecture"]: x for x in data["Installers"]}
            for cpu, host in [("x64", "windows-amd64"), ("arm64", "windows-arm64")]:
                asset = lock["platforms"][host]
                if (installers[cpu]["InstallerSha256"].lower() != asset["sha256"]
                        or not installers[cpu]["InstallerUrl"].endswith("/" + asset["file"])):
                    raise ValueError("incorrect WinGet installer for " + cpu)
