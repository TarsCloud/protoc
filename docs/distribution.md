# tarsc candidate packages

[中文](distribution.zh.md) · [Replay the RPC suite](../test/compat/README.md)

Development preview. Use the host OS and architecture even when cross-compiling your application. Running the binary requires neither Go nor Python.

## P13 project installation

In a language checkout with `tarsc.lock` and `scripts/`, run `sh scripts/install-tarsc.sh` or `.\scripts\install-tarsc.ps1` in Windows PowerShell. For offline use, append `--assets DIRECTORY` or `-Assets DIRECTORY`. Builds use `--ensure` (PowerShell `-Ensure`) to verify local tools and the shared cache, installing a matching tool if missing. Set `TARSC_AUTO_INSTALL=0` for local lookup only or `TARSC_OFFLINE=1` to prevent downloads. `--resolve` (`-Resolve`) always stays read-only. Explicit installation ignores the automatic installation switch. Unpublished development builds need matching ZIPs or a configured TARSC_MIRROR. The bundled SDK instructions in P8 and P9 apply to historical releases.

Set `TARSC_ASSETS_DIR` to the absolute directory containing the host ZIP. Both the CNB and lockfile names work. If the ZIP is missing, the installer can download it unless `TARSC_OFFLINE=1`. A checksum failure stops installation.

Explicit `--assets` or `-Assets` takes precedence over the environment and fails if the file is missing. The lockfile name takes priority when both names exist.

## Install a prebuilt binary

Verify the host ZIP from a trusted channel before extracting it. Run the commands from the extracted directory. The Go executable handles installation, removal, lock resolution and SDK assembly. Installing this binary needs no lock, network, Go or Python.

```bash
./tarsc install --prefix "$HOME/.local" --alias tars2cpp
"$HOME/.local/bin/tarsc" --version
./tarsc uninstall --prefix "$HOME/.local"
```

On Windows use `.\tarsc.exe install --prefix C:\Tars`. Uninstall from the extracted copy to avoid removing a running executable. Without a lock the digest must match the current binary. The installer preserves existing files and understands historical receipts. Installation requires hard links. Pass --lock explicitly to manage another locked version.

## Build, install and roll back

From the compiler checkout, use `go build -o tarsc ./cmd/tarsc` for a host build. Packaging requires Go 1.25+ and Bash. The build records the source revision when available and marks uncommitted compiler changes as dirty.

```bash
bash build.sh dist
./dist/tarsc install --lock dist/tarsc.lock --assets dist --prefix "$HOME/.local"
"$HOME/.local/bin/tarsc" --version
"$HOME/.local/bin/tarsc" -o cpp:gen/cpp -o java:gen/java --manifest_out=gen/files.json hello.tars
./dist/tarsc uninstall --lock dist/tarsc.lock --prefix "$HOME/.local"
```

With existing assets, skip the build and put the verified host executable, trusted lock and ZIP in dist. To roll back, uninstall with the current lock and reinstall the previous locked package. The cache remains available.

## Share one binary

Commit a verified tarsc.lock to each project. Obtain the lock from a trusted source. Archive and executable SHA-256 values are checked separately. Run `./dist/tarsc resolve --lock dist/tarsc.lock --assets dist` and pass the resulting path as TARSC_EXECUTABLE. The [Gradle](../integration/gradle/tarsc.gradle.kts) and [Cargo](../integration/cargo/build.rs) examples exercise code generation from idl/hello.tars.

1. Explicit TARSC_EXECUTABLE and legacy TARSC_BIN must agree and match the lock. An invalid override fails immediately.
2. Check PATH and then TARSC_CACHE_DIR (default ~/.tars/versions). Cache entries are isolated by version, host and binary hash.
3. On a miss, prefer --assets. TARSC_OFFLINE=1 forbids downloads. Downloads default to CNB Maven. A custom TARSC_MIRROR serves vVERSION/FILENAME. Check that the lock and archive came from the same build if verification fails. Invalid packages are never promoted into the cache.

## CLI and migration limits

- Keep using -o, --LANG_out, --LANG_opt, -I and --dependency_out. --manifest_out (alias --manifest) writes a sorted JSON files array of generated code paths relative to the calling directory unless absolute paths were supplied. ZIP/JAR files count as single outputs. Metadata and the manifest itself are excluded. Stale files are not removed automatically.
- `tarsc --compat=tars2cpp --with-tars --dir=gen hello.tars` selects the same adapter as a tars2cpp link. Put --compat first. Fixed-prefix installs create only tarsc unless --alias is requested.
- tars2cpp, tars2py, tars2python, tars2node, tars2java, tars2php, tars2c, tars2android, tars2cs and tars2oc accept --dir and --include. C++, Python and Node also accept --with-tars. tars2go supports -outdir, -include and -module, combining the module and output subdirectory for imports. C++ --header=servant maps to --cpp_opt=header=servant and prefixes dependency headers with servant/. In Go compatibility mode -I maps imports and -include searches for IDL files. Node supports --client, --server, --ts and --dts. PHP configuration files use the updated Composer entry point.
- All 12 backends have generation smoke tests. C++, Go, Java and Rust passed 16 RPC pairs on macOS arm64. C++ passed the callback fixture. Go Echo and Python Hello passed [local RPC tests](../test/compat/README.md). Node JS and TS clients and PHP TARS/TUP passed separate loopback checks. Other backends have no full RPC result in this run.

[C#, Swift, Objective-C and independent tools (preview)](other-tools.md)

[Migration and rollback (preview)](migration.md)

## P8 offline packages and command aliases

Development preview. Run `bash build.sh dist` to produce host ZIPs, a lock, a host executable with embedded SDK helpers and tarsc-sdk.tar.gz with tarsc-sdk.sha256. Verify the entire SDK archive through a trusted release channel before extraction. It includes executable CMake and Node helpers. Consumers of integrated packages can keep their commands without environment overrides. Historical packages retain their defaults.

The example stages a fresh offline SDK and separately installs fixed-version commands. Repeat --alias for tars2cpp, tars2go, tars2node, tars2c, tars2cs, tars2oc, tars2android, tars2py or tars2python. Use a fresh prefix. Conflicts preserve existing files and roll back newly created links. Uninstall checks the receipt, compiler digest and link identity.

```bash
set -e
unset TARSC_EXECUTABLE TARSC_BIN
work=$(mktemp -d)
./dist/tarsc bundle --lock dist/tarsc.lock --assets dist --prefix "$work/project"
./dist/tarsc install --lock dist/tarsc.lock --assets dist --prefix "$work/local" \
    --alias tars2cpp --alias tars2node
"$work/local/bin/tars2cpp" --dir="$work/out" hello.tars
test -s "$work/out/hello.h"
./dist/tarsc uninstall --lock dist/tarsc.lock --prefix "$work/local"
```

Extract the verified archive into a fresh release tree or replace `$work/project` above with the destination below. Preserve the tarsc-sdk directory and executable permissions. Check the original commands and rollback before release.

| Project | Parent directory of tarsc-sdk and behavior |
| --- | --- |
| Java and Rust | Release root of each checkout. Gradle and the Cargo interop example select host binaries. Tested without Java tools/protoc and tools/tarsc-bin or Rust protoc |
| C++ and Python | Source release root. Native CMake builds produce legacy command names. Integrated wheels ship the host tarsc and lock behind tars2py. Validate cross builds separately |
| Node and Web | Root of @tars/nodetools-cli and web/rpc/proxy respectively. New templates resolve the installed CLI package to avoid processing binaries as text. Both Web create.sh scripts remain |
| PHP | Root of phptars/tars2php. The original Composer entry and PHP configuration remain |
| Go | From TarsGo use `go run tars/tools/tars2go/release/stage.go /path/to/tarsc-sdk /new/path/tars2go` to stage a separate candidate module. Go 1.16+ embeds one platform binary and uses a digest-specific cache on first run. Check external users of old Go subpackages before publication |

Overrides must match the effective lock in integrated packages. Unsetting overrides restores the current package default. Restore the previous complete SDK or package to recover a retired implementation. Standalone aliases select a fixed installation without consulting project locks.

## P9 managed installs and signed updates

Run `./tarsc install` offline and add `~/.tars/bin` to PATH. On Windows the installer uses an NTFS directory junction under `%USERPROFILE%\.tars`. Use `tarsc list`, `tarsc use VERSION`, `tarsc rollback` and `tarsc uninstall`. Managed installs provide aliases including tars2case and tarsmerge. Fixed installations still take --prefix and explicit --alias flags. Use --prefix ~/.local for the former default location.

Supported hosts are linux-amd64, linux-arm64, linux-armv7, darwin-amd64, darwin-arm64, windows-amd64 and windows-arm64. Integrated packages verify the bundled tool and run `share --lock FILE` offline. They reuse ~/.tars/versions or TARSC_CACHE_DIR. Explicit resolve can still download locked assets. TARSC_OFFLINE=1 blocks downloads and online updates.

Use `tarsc check-update` and `tarsc upgrade` for stable releases, or `tarsc install --version VERSION` for a specific release. Global switches leave project locks intact. Back up the project lock before `tarsc update-lock --lock ./tarsc.lock`. This downloads the host tool and replaces the lock. Other hosts need matching binaries too. CMake 3.19+, Gradle, Rust interop, Node/Web and PHP accept a project lock beside the SDK. Repackage Go modules and Python wheels to change their pin.

Set TARSC_PUBLIC_KEY at build time to embed a trusted hex-encoded 32-byte Ed25519 public key. The same variable at runtime overrides it for private mirrors. Updates fail closed without a trusted key. In a protected release environment, run `go run ./cmd/sign-lock dist/tarsc.lock < /secure/seed.hex` with a hex-encoded 32-byte private seed. Compare the printed public key with the pinned key. Never distribute the seed. Publish the original lock bytes and raw tarsc.lock.sig alongside the ZIPs.

The default client selects the highest stable version in CNB Maven metadata and downloads the versioned lock, signature and ZIP from [the same repository](release.md#cnb-maven-mirror). A TARSC_MIRROR root serves latest/{tarsc.lock,tarsc.lock.sig} and vVERSION/{tarsc.lock,tarsc.lock.sig,host ZIPs}. The signature protects the lock, which pins both archive and executable SHA256. Failed verification leaves the active version intact.

### Signed releases

Pushing a stable version tag now starts the [automated release](release.md). PRs do not publish. Manual dispatch can still create a draft for an unpublished tag.

With a read-only home, share returns the verified bundled binary if it matches the lock. A different project pin still requires a matching cached binary.
