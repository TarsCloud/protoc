"""Create channel metadata from the tested host ZIPs, without rebuilding tarsc."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import zipfile

PROJECT = "https://github.com/TarsCloud/protoc"
ID = "TarsCloud.Tarsc"
SCHEMA = "1.10.0"
DEBIAN = {"amd64": "amd64", "arm64": "arm64", "armv7": "armhf"}


def sha(data):
    return hashlib.sha256(data).hexdigest()


def verify(dist, spec):
    hosts = {"linux-" + arch for arch in DEBIAN}
    hosts.update(os + "-" + arch for os in ("darwin", "windows") for arch in ("amd64", "arm64"))
    if set(spec["platforms"]) != hosts:
        raise ValueError("unexpected platform matrix")
    for host, asset in spec["platforms"].items():
        name = f"tarsc-v{spec['version']}-{host}.zip"
        archive = dist / name
        if asset["file"] != name or sha(archive.read_bytes()) != asset["sha256"]:
            raise ValueError("bad archive " + name)
        exe = "tarsc.exe" if host.startswith("windows") else "tarsc"
        with zipfile.ZipFile(archive) as z:
            if z.namelist() != [exe] or sha(z.read(exe)) != asset["binary_sha256"]:
                raise ValueError("bad binary " + name)


def formula(out, version, assets, url):
    lines = ['class Tarsc < Formula', '  desc "IDL compiler for the Tars RPC framework"',
             f'  homepage "{PROJECT}"', f'  version "{version}"', '  license "BSD-3-Clause"']
    for system, host in (("macos", "darwin"), ("linux", "linux")):
        lines.extend(["", f"  on_{system} do"])
        for cpu, arch in (("arm", "arm64"), ("intel", "amd64")):
            entry = assets[f"{host}-{arch}"]
            lines.extend([f"    on_{cpu} do", f'      url "{url}/{entry["file"]}"',
                          f'      sha256 "{entry["sha256"]}"', "    end"])
        lines.append("  end")
    lines.extend(["", "  def install", '    bin.install "tarsc"', "  end", "",
                  "  test do", '    assert_match version.to_s, shell_output("#{bin}/tarsc --version")',
                  "  end", "end", ""])
    (out / "tarsc.rb").write_text("\n".join(lines))


def winget(out, version, assets, url):
    common = f"PackageIdentifier: {ID}\nPackageVersion: {version}\n"
    installers = """InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
- RelativeFilePath: tarsc.exe
  PortableCommandAlias: tarsc
Commands:
- tarsc
Installers:
"""
    for cpu, arch in (("x64", "amd64"), ("arm64", "arm64")):
        entry = assets["windows-" + arch]
        installers += f"""- Architecture: {cpu}
  InstallerUrl: {url}/{entry['file']}
  InstallerSha256: {entry['sha256'].upper()}
"""
    locale = f"""PackageLocale: en-US
Publisher: TarsCloud
PublisherUrl: https://github.com/TarsCloud
PackageName: Tars IDL Compiler
PackageUrl: {PROJECT}
License: BSD-3-Clause
ShortDescription: Generate code from Tars interface definition files.
Moniker: tarsc
ReleaseNotesUrl: {PROJECT}/releases/tag/v{version}
"""
    with zipfile.ZipFile(out / "winget.zip", "w", zipfile.ZIP_DEFLATED) as z:
        for suffix, kind, body in [("", "version", "DefaultLocale: en-US\n"),
                                   (".installer", "installer", installers),
                                   (".locale.en-US", "defaultLocale", locale)]:
            schema = f"# yaml-language-server: $schema=https://aka.ms/winget-manifest.{kind}.{SCHEMA}.schema.json\n\n"
            text = schema + common + body + f"ManifestType: {kind}\nManifestVersion: {SCHEMA}\n"
            z.writestr(ID + suffix + ".yaml", text.replace("\n", "\r\n"))


def debs(out, version, assets):
    for arch, deb_arch in DEBIAN.items():
        entry = assets["linux-" + arch]
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            root.chmod(0o755)
            (root / "DEBIAN").mkdir()
            (root / "DEBIAN/control").write_text(f"""Package: tarsc
Version: {version}
Section: devel
Priority: optional
Architecture: {deb_arch}
Maintainer: TarsCloud <noreply@github.com>
Homepage: {PROJECT}
Description: Tars interface definition language compiler
 Generate source code from Tars IDL files for multiple languages.
""")
            tool = root / "usr/bin/tarsc"
            tool.parent.mkdir(parents=True)
            with zipfile.ZipFile(out / entry["file"]) as z:
                tool.write_bytes(z.read("tarsc"))
            tool.chmod(0o755)
            subprocess.run(["dpkg-deb", "--root-owner-group", "-Zxz", "--build", tmp,
                            out / f"tarsc_{version}_{deb_arch}.deb"], check=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("dist", type=Path)
    parser.add_argument("out", type=Path)
    parser.add_argument("--metadata-only", action="store_true")
    args = parser.parse_args()
    dist, out = args.dist, args.out
    spec = json.loads((dist / "tarsc.lock").read_text())
    version = spec["version"]
    if not re.fullmatch(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", version):
        raise ValueError("stable releases require X.Y.Z")
    verify(dist, spec)
    out.mkdir()
    assets = spec["platforms"]
    url = f"{PROJECT}/releases/download/v{version}"
    formula(out, version, assets, url)
    winget(out, version, assets, url)
    if args.metadata_only:
        return
    for name in [a["file"] for a in assets.values()] + [
        "checksums.txt", "tarsc.lock", "tarsc-sdk.tar.gz", "tarsc-sdk.sha256",
        "tarsc-compat.tar.gz", "tarsc-compat.sha256", "scripts/install-tarsc.sh",
        "scripts/install-tarsc.ps1"
    ]:
        shutil.copyfile(dist / name, out / Path(name).name)
    shutil.copyfile(Path(__file__).resolve().parents[1] / "install-apt.sh", out / "install-apt.sh")
    debs(out, version, assets)


if __name__ == "__main__":
    main()
