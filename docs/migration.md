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
| tars2node --ts --web Models.tars | tarsc --compat=tars2node --ts --web Models.tars | Generates ModelsTars.ts with classes, enums and constants. Use `tarsc --ts_out=. --web Models.tars` or `--ts_opt=web=true` for the same models. Arrays and maps use native types without Tars runtime dependencies. Pass referenced model files as inputs too. Incompatible with --client and --server. |
| php tars2php.php tars.proto.php | Keep the command and configuration after updating the Composer entry point. Enable phptars at runtime | Check dstPath and namespacePrefix. Composer mode does not accept --coder. Migrate c_struct and UniPacket to TARS_Struct and TUPAPI |

## Compatibility options

These options apply to builds from the updated source. Built-in generators reject unknown options, invalid values and incompatible output modes.

- For Node.js and TypeScript, use `--compat=tars2node --ts --r --base=idl --dir=gen Service.tars`. Relative input, output and include paths resolve against idl. With `--relative`, missing files fall back to their basename in the base directory. Use `--r` to emit separate dependency models. Models alone do not need @tars/rpc.
- The default is `--long-type=number`. Choose `--long-type=string` or `--long-type=bigint` for exact 64-bit integers. Native examples include `--ts_out=runtime=tars,long_type=bigint:gen` and `--ts_out=web,long_type=string:gen`. BigInt requires ES2020. Preserve precision at the source and pass large integers as decimal strings in JSON.
- Classic models default booleans to true as in 20200627. Use `--bool-default=false` to match 20240216. Web models default to false. Enums default to their first member. Explicit IDL defaults take precedence. Use `--enum-reverse-mappings` for numeric lookups in JS and `--string-binary-encoding` for Buffer strings. String map keys remain text.
- C++ `--currentPriority` prefers files in the current directory. SDKs with tracing support can trace synchronous, asynchronous and deferred replies. Use `--without-trace` to disable tracing or `--unjson` to omit parameter values.
- Python `--base-package=com.example` generates `com/example/Module/File.py` with qualified imports using tars.kernel. The compatibility entry point defaults to flat output.
- Android `--agent` generates Agents and callbacks for the legacy TUP SDK and conflicts with `--client`. Objective-C `--header` prefixes dependency headers.

### Optional legacy flags

- `tars2node --r-minimal Root.tars` emits only the dependencies needed by the explicit inputs. All explicit input models remain available. `--r-reserved=Lib::Extra,Lib::Limit` implies minimal recursion and keeps those members and their dependencies too.
- `tars2node --optimize=s` keeps stream codecs and omits `create`, `new`, `toObject`, `readFromObject`, `toBinBuffer` and struct key helpers on entry models. Keep the default `--optimize=0` when using these APIs or struct map keys.
- `tars2cpp --sql` generates `toSql` and `fromSql` using TarsCpp MySQL support and MySQL headers. Containers and nested structs use JSON. `--xml` adds XML methods to structs. Use `'--xml=[echo,get*]'` to dispatch XML requests for matching operations. `--tarsMaster` uses the legacy SDK setter or passes `TARS_MASTER_KEY` through the request context on newer SDKs.
- `tars2android --with-charset=GBK` leaves Java source unchanged as in the original generator. Configure the runtime input and output streams for GBK on the wire.

### Defaults and existing callers

- Java and Android omit optional scalars, enums and strings equal to their IDL defaults. For byte comparisons, use `tars2java --check-default=false Sample.tars` or `tars2android --check-default=false Sample.tars`. Native forms are `--java_out=check-default=false:gen` and `--android_out=check-default=false:gen`. For Sample's Msg with id 42 and empty text, the default encoding is `002a`. Disabling the check emits `002a1600`. Null references remain omitted.
- When migrating Java plugin settings, `tars2java` also accepts `--checkDefault=false` and `--packagePrefixName=com.example.`. The latter matches `--package-prefix=com.example`. Use `--servant=true` for server interfaces and `--servant=false` for clients. Omit it to generate both. Native options are `package_prefix` and `mode=servant|client|all`. These CLI mappings leave Maven plugin TUP and charset settings for project-specific verification.
- Go and Java reset missing optional fields to IDL defaults when decoding into a reused object. Reading `002a` clears Msg.text. Applications that merge updates should track field presence and merge explicitly. The write option leaves decoding unchanged.
- For C enum members shared across modules use qualified names such as `Alpha_State_Ready`. The first included header supplies the short alias by default. Use `--c_out=enum_prefix=true:gen` to emit only qualified names.
- Use `tars2oc` for TarsObjectV2, `--objc_out=models_only:gen` for Foundation and `--swift_out=models_only:gen` for Swift Codable models. Kotlin uses `--kotlin_out=gen` and is tested independently as a new backend.

### TUP and historical SDKs

TUP is the protocol name. Historical SDKs retain WUP in some filenames, packages and types. Existing scripts can keep their flags.

Use `tarsc --compat=tars2python --legacy-sdk --dir=gen Sample.tars` to select the original SDK layout. For tars2android, tars2cs, tars2python (including tars2py) and tars2php, `--legacy-sdk` selects `--agent`, `--runtime=wup`, `--runtime=legacy` and `--tup` respectively. Existing defaults remain unchanged. Agent requires the original SDK and conflicts with `--client`. Generate into separate directories to avoid stale types.

- `tars2cs --runtime=tup Sample.tars` is the default for the C# compatibility tool. It uses `Tup.Tars` and emits `Sample_const.cs` per IDL. The native form is `--csharp_out=compat=tars2cs,runtime=tup:gen`. Projects referencing `Wup.Tars` should keep their existing `--runtime=wup`. It also merges constants and enums into `<module>_const.cs`. Pass all relevant IDLs in one invocation.
- PHP accepts `--tup`, `--runtime=tup` and the native form `--php_out=compat=tup:gen`. Existing `--wup`, `--runtime=wup` and native `compat=wup` produce identical files.
- `tars2php --tup Sample.tars` emits `Sample_wup.php` for the legacy `tars.php` runtime. Each of `--coder`, `--header`, `--with-tars` and `--check-default` selects this mode and conflicts with `--composer`. Like the old C++ tool, it emits only `c_struct` codecs and writes all fields even with `--coder`. Without these options the default remains phptars.

### Historical callers and runtimes

- C++ synchronous dispatch reads and writes JSONVERSION messages with the return key `tars_ret`. Use `--unjson` to disable JSON support. Services can override the rvalue overload for complex inputs. It forwards to the existing implementation by default.
- Node.js restores models, defaults and supplied out arguments from JSON requests. TS clients and declarations expose `SharedFunctionInfo`, static operation descriptors and enum metadata. Install `@tars/rpc` and `@tars/stream` for RPC.
- Android models expose public `clone()`, `equals()` and `hashCode()` and compare declared keys when present.
- `tars2python --runtime=legacy Sample.tars` emits `com/qq/Demo/Sample.py` for module Demo and subclasses the old SDK's `tars.__rpc.ServantProxy`. The native option is `--python_out=runtime=legacy:gen`. The default remains tars.kernel.
- `tars2php --runtime=protocol Sample.tars` uses the historical `Tars\Protocol` models and codecs. The native option is `--php_out=compat=protocol:gen`. Proxies inherit `Tars\Client\CommunicatorConfig`. Register your transport with `$proxy->tarsSetInvoker($callable)` before calling a method or the proxy throws `LogicException`. The callback receives the method name and an array with references for out arguments. Composer and the default CLI still use phptars.
- `tarsc --rust_out=enum_default=first:gen Sample.tars` selects the first member for enums without explicit defaults. The default policy uses zero. Explicit zero and unknown values survive decoding.

## Rehearse rollback

1. Stop rollout for the affected language on checksum, offline resolution, API, encoding or RPC failure. Save the command, IDL, hashes and logs.
2. Run `unset TARSC_EXECUTABLE TARSC_BIN`. Remove build and CI overrides. Configure a fresh CMake directory with the previous SDK. Reinstall the previous wheel if the candidate was bundled. Restore launchers and PATH. Restore the previous Java, Rust and PHP packages to recover their old generators.
3. For a shared installation, [uninstall with the current lock](distribution.md) and install the previous verified package with its lock. Preserve old assets and documentation links.
4. Regenerate in an empty directory, compile existing callers and rerun the failing case and [mixed RPC tests](../test/compat/README.md). Record results before restoring stable settings. Keep handwritten files separate.

The standalone `tools/tars2python` was removed. Use `--runtime=legacy` with an older SDK for `tars.__rpc`. Check imports and output directories before migrating to the wheel. See [C++ compatibility tools](other-tools.md).
