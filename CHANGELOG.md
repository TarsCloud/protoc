# Compiler changelog

[中文](CHANGELOG.zh.md) · [Compatibility notes](docs/release-notes.md)

## 1.0.0

- [Installation guide](docs/release.md) for seven host packages, Homebrew, APT and WinGet.
- Built install, uninstall, resolve and bundle into tarsc. Existing locks and receipts remain compatible. Go now produces ZIPs, SDKs and checksums.
- Added host packages, checksum locks, offline cache, shared installation and output manifests.
- Added opt-in project integration and CLI adapters for existing layouts. [Migration and rollback](docs/migration.md) covers flags and output paths.
- Added mixed-generation RPC tests and Go peers for Python, Node and PHP.
- Existing defaults and legacy implementations remain. Check C++ header differences, Go module merging and Python output directories before switching.
