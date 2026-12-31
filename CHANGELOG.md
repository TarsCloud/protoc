# Compiler changelog

[中文](CHANGELOG.zh.md) · [Compatibility notes](docs/release-notes.md)

## 1.1.7 (2026-12-31)

- Running `tarsc` without arguments displays help and exits with code 0. Compilation options without input still return an error.

## 1.1.6 (2026-12-31)

- Allow regeneration over files with different source IDs or generator tags. Conflicting outputs within one invocation still fail.

## 1.1.5 (2026-12-27)

- Restore legacy generator options, SDK layouts and caller APIs, including TypeScript web models and Kotlin named arguments.
- Preserve WUP aliases for TUP and test exact 64-bit integers, real SDK builds, cross-language RPC and candidate installation.

## 1.1.3 (2026-12-24)

- Fixed semantic validation and code generation for enum members used as defaults on integer fields.

## 1.1.2 (2026-12-18)

- Compiler, legacy and installation commands select Chinese or English from the locale. Override with `--lang=en|zh` or `TARSC_LANG`. Generated files and machine-readable output stay unchanged.
- Added native locale and byte-for-byte generation checks for all 14 generators on Windows, macOS and Linux. Handbook checks accept both version labels.

## 1.1.1 (2026-12-18)

- Share a version banner and contact email across language tools, `tars2case` and `tarsmerge`. The `tars2case --version` command now prints the full banner.
- Publish signed packages to CNB Maven and use it by default in new installers. Existing v1.1.0 locks remain valid.
- Expand cross-platform, SDK and handbook regression coverage.

## 1.1.0 (2026-12-17)

- Keep built-in C++ protocol header guards compatible with existing TarsCpp SDKs.
- Fixed generation across Windows drives while retaining source ownership checks. Rust enums now default to zero when no IDL default is specified.
- Ported `tars2case` to Go. Keep using the original command or run `tarsc case` or `tarsc --compat=tars2case` for JSON and web output.
- Improved multi-file builds, nested response files, dependency lists and descriptor sets. Check names, output paths and source ownership before overwriting generated files.
- Fixed cross-file references, defaults and identifiers across language generators. C++ proxies forward `routekey` in request status, and `pb2tarscpp` writes through the Protobuf generator context.
- Added [developer handbook regression tests](test/handbook/README.md) and expanded C# codec and Python response packet coverage.
- Added live Homebrew and APT installation checks and detection of unsigned WinGet contributor agreements.

## 1.0.0

- [Installation guide](docs/release.md) for seven host packages, Homebrew, APT and WinGet.
- Built install, uninstall, resolve and bundle into tarsc. Existing locks and receipts remain compatible. Go now produces ZIPs, SDKs and checksums.
- Added host packages, checksum locks, offline cache, shared installation and output manifests.
- Added opt-in project integration and CLI adapters for existing layouts. [Migration and rollback](docs/migration.md) covers flags and output paths.
- Added mixed-generation RPC tests and Go peers for Python, Node and PHP.
- Existing defaults and legacy implementations remain. Check C++ header differences, Go module merging and Python output directories before switching.
