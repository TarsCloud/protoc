# Moving from bundled generators to a shared tarsc

[中文](migration.zh.md) · [Installation and offline verification](distribution.md) · [Draft release notes](release-notes.md) · [Changelog](../CHANGELOG.md)

P10 developer snapshots default to the bundled 2.0.0-dev compiler. Previously published packages are unchanged. Keep the previous lock, SDK, wheel, generated files and versioned instructions.

## Try a clean output directory

From the compiler checkout, use a trusted dist/tarsc.lock, host ZIP and extracted dist/tarsc from the same build. Maintainers can create these with `bash build.sh dist`. Projects consuming prebuilt packages need no Go compiler for generation. Fixed-prefix installs provide tarsc by default and accept optional --alias flags. Project launchers or explicit compatibility flags supply legacy commands.

```bash
set -e
unset TARSC_BIN TARSC_EXECUTABLE
compiler=$(TARSC_OFFLINE=1 ./dist/tarsc resolve --lock dist/tarsc.lock --assets dist)
export TARSC_EXECUTABLE="$compiler"
out=$(mktemp -d)
"$compiler" --version
"$compiler" --compat=tars2cpp --with-tars --dir="$out" hello.tars
test -s "$out/hello.h"
```

## Map existing projects

Use `"$compiler"` for tarsc below. Work in a copy of the original IDL directory with fresh output. Verify the binary before passing it directly to a build.

| Existing entry | Candidate | Check |
| --- | --- | --- |
| tars2cpp --dir=gen hello.tars | tarsc --compat=tars2cpp --dir=gen hello.tars | Include gen/hello.h. Configure a fresh CMake tree with -DTARSC_EXECUTABLE and retain the original --header and --with-tars settings |
| Java Gradle and Rust Cargo | Export TARSC_EXECUTABLE and rerun the original tasks | Preserve package prefixes, Gradle source directories and Rust OUT_DIR. Keep the JVM integration for Kotlin |
| tars2go -module EchoTestServer -outdir tars-protocol EchoTest.tars | Keep the updated launcher or replace tars2go with tarsc --compat=tars2go | Import EchoTestServer/tars-protocol/StressTest. In compatibility mode -include finds IDLs and -I maps imports |
| Python wheel tars2py or tars2python --dir=Test Hello.tars | tarsc --compat=tars2py --dir=Test Hello.tars | Import HelloProxy from Test.Hello. Native --python_out=. adds the module directory |
| tars2node --client NodeTars.tars | tarsc --compat=tars2node --client NodeTars.tars | Expect NodeTarsProxy.js or add --ts for .ts. Use --server for services and keep handwritten Imp files. Run npm run generate in new templates |
| php tars2php.php tars.proto.php | Keep the command and configuration after updating the Composer entry point. Enable phptars at runtime | Check dstPath and namespacePrefix. The --coder option was removed. Migrate c_struct and UniPacket to TARS_Struct and TUPAPI |

## Rehearse rollback

1. Stop rollout for the affected language on checksum, offline resolution, API, encoding or RPC failure. Save the command, IDL, hashes and logs.
2. Run `unset TARSC_EXECUTABLE TARSC_BIN`. Remove build and CI overrides. Configure a fresh CMake directory with the previous SDK. Reinstall the previous wheel if the candidate was bundled. Restore launchers and PATH. Restore the previous Java, Rust and PHP packages to recover their old generators.
3. For a shared installation, [uninstall with the current lock](distribution.md) and install the previous verified package with its lock. Preserve old assets and documentation links.
4. Regenerate in an empty directory, compile existing callers and rerun the failing case and [mixed RPC tests](../test/compat/README.md). Record results before restoring stable settings. Keep handwritten files separate.

The standalone `tools/tars2python` was removed. Keep an older SDK for `tars.__rpc` or `--base-package`. Check imports and output directories before migrating to the wheel. See [C++ compatibility tools](other-tools.md).
