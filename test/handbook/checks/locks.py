"""Check the version printed in the guide, SDK metadata and the actual host tool."""
import hashlib
import platform
import re

from checks.core import require


def verify_lock(text, data, binary, info):
    match = re.search(r"均锁定 `([^`]+)`，其编译器提交为 `([a-f0-9]{7,40})`", text)
    require(match and match[1] == data["version"] and data["commit"].startswith(match[2]),
            "SDK version or commit differs from versions.md")
    require(re.search(r"^版本: " + re.escape(data["version"]) + "$", info, re.M)
            and "(" + data["commit"] + ")" in info, "Wrong compiler build")
    arch = platform.machine().lower()
    arch = {"x86_64": "amd64", "armv7l": "armv7", "armv8l": "armv7"}.get(arch, arch)
    host = platform.system().lower() + "-" + arch
    entry = data["platforms"].get(host)
    require(entry and hashlib.sha256(binary).hexdigest() == entry["binary_sha256"],
            "Wrong compiler for " + host)
