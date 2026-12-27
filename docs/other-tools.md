# C#, Swift, Objective-C and independent tools (preview)

Run at the protoc repository root with a verified P6 or newer host executable. Use separate empty directories for each mode to keep stale proxies out of the build.

```bash
export TARSC_EXECUTABLE=/absolute/path/to/tarsc
idl=test/compat/p6/Sample.tars
"$TARSC_EXECUTABLE" --csharp_out=gen/cs "$idl"
"$TARSC_EXECUTABLE" --swift_out=models_only:gen/swift "$idl"
"$TARSC_EXECUTABLE" --objc_out=models_only:gen/objc "$idl"
```

| Target | Output and local checks | Compatibility limits |
| --- | --- | --- |
| C# | Demo contains Sample.cs, TarsCodec.cs, EchoPrx.cs and EchoServant.cs. Mono 6.13.0 and Roslyn 3.7.0 passed codec and in-process sync and async calls. Sync supports out parameters. Async exposes the return value only | Native mode requires invocation functions. Network RPC is untested. `--compat=tars2cs --dir=gen` emits per-type Com/QQ/Demo/*.cs with original property names for Tup.Tars. Supports --base-package and accepts --with-servant without emitting RPC |
| Swift | Demo/DemoTypes.swift uses Foundation and Codable. Apple Swift 6.2.4 passed a JSON round trip | Use `--swift_out=codec_only:gen` with TarsKit from tup-swift for binary scalars and byte vectors. The default RPC mode still requires a separate runtime |
| Objective-C | DemoSample.h and DemoSample.m use NSObject. Object creation and property access passed with Apple Clang 17, ARC and Foundation | Default proxies are placeholders. Use `--compat=tars2oc --dir=gen` for per-type DemoMsg.h and DemoMsg.m using TarsObjectV2.h. Supports --arc, --nonamespace and --with-namespace=ZZ |

Apple models_only emits data models only. These four compatibility commands generate types and codecs only. Installed aliases can also be invoked directly.

```bash
for tool in tars2c tars2cs tars2oc tars2android; do
  "$TARSC_EXECUTABLE" --compat="$tool" --dir="gen/$tool" "$idl"
done
```

## Replay

From the protoc root run `bash test/compat/p6/run.sh cs` or `bash test/compat/p6/run.sh apple`. C# needs mono and Roslyn csc. Alternatively set CSC_EXE to the absolute path of csc.exe. Apple checks require swiftc, clang and the macOS SDK. The script builds and runs Sample.tars in a temporary directory and checks test/example.tars.

Run `bash test/compat/p6/run.sh all` to compare encoded Msg bytes. Requires sibling cpp and tup repositories and a C compiler. Set LEGACY_BIN to the directory containing tarsmerge and tars2case. Set ANDROID_TEST_CP to test Android codecs through the TarsJava adapter.

## Android codecs

For a direct TCP client use `tarsc --android_out=client:gen Sample.tars` or `tars2android --client --dir=gen Sample.tars`. The generated prx.Demo.EchoPrx supports blocking and Future calls, Holder outputs and context. Void operations without output parameters also get a one-way method. Use the tars-android and tars-codec JARs from TarsJava. Use `--agent` for legacy Agents and callbacks. Custom third-party extends-package values are unsupported in client mode.


`tarsc --android_out=gen Sample.tars` and `tarsc --compat=tars2android --dir=gen Sample.tars` use the same generator. The installed tars2android alias also works. By default, interfaces produce no Agent, callback or server code. The default preserves module case and uses com.tars.tup.tars. Pass included files as inputs to generate their types. Start in an empty directory since existing Agents are left untouched.

The standalone tars-codec JAR supports the default Android package names. Keep existing RPC dependencies and avoid mixing this JAR with tars-common-api. Use `--android_out=runtime=tarsjava:gen` to target TarsJava directly. This option excludes extends-package. Optional scalars, enums and strings equal to their defaults are omitted by default. Set `--check-default=false` to send them explicitly. Missing fields of these types reset to their schema defaults.

`--with-charset=GBK` preserves the original behavior. Set the encoding on the runtime streams. Options include `--base-package=org.example`, `--extends-package=com.tars`, `--not-force-array`, `--check-default=true`, `--with-JavaBeanRule` and `--include`. Vectors default to arrays. In list mode vector<byte> still maps to byte[]. Native CLI example: `--android_opt=base-package=org.example,not-force-array=true`. Set the charset on the streams. Models retain the legacy equals, clone and hashCode methods.

## Test cases and the Protobuf plugin

`tars2case`, `tarsc case` and `tarsc --compat=tars2case` share the Go parser. The default produces a .case per operation. Use --json for .case and .desc files or --web for JSON per interface. Web mode writes to stdout without --dir. Use --out to specify a basename without an extension. Use separate directories for interfaces with overlapping method names to avoid overwrites.

The compatibility source archive contains only the optional pb2tarscpp plugin. Standalone builds require Protobuf and libprotoc.

```sh
tarsc case --dir=cases Sample.tars
tarsc --compat=tars2case --json --dir=json Sample.tars
tars2case --web --dir=web --out=api Sample.tars
cmake -S compat/cpp -B build/compat -DTARS_PROTOBUF=ON
cmake --build build/compat --parallel 3
```

| Legacy command | Scope |
| --- | --- |
| `tars2c --dir=gen Sample.tars` | Go `tarsc --c_out=gen Sample.tars` emits Sample.c and Sample.h for Tars_c.h and Tars_c.c. Supports --header, --include and --check-default=false |
| `tars2android --dir=gen Sample.tars` | Go tarsc emits Android Java structs, enums, constants and TUP codecs under prx.Demo. Add `--client` for lightweight RPC. Use `--agent` with the legacy TUP SDK |
| `tars2case --json Sample.tars` or `tars2case --web Sample.tars` | Go tarsc generates benchmark, JSON and Web cases |
| `tarsmerge --out=merged.tars Box.tars` | P10 uses `tarsc merge --out=merged.tars Box.tars` with the same command alias |
| `tars2cs` and `tars2oc` | Go tarsc generates per-type codecs for Tup.Tars and TarsObjectV2.h respectively. C# defaults to `--runtime=tup`. Use `--header` for Objective-C dependency headers. Both omit RPC |
| `tools/tars2php` | Use `--runtime=protocol` with Tars\Protocol and supply the proxy transport. Projects with a legacy tars.php can generate `*_wup.php` using `--tup`. Both Composer and standalone output use phptars `TARS_Struct`. Standalone files include the interface and proxy. Set the servant name in the client configuration |
| `pb2tarscpp` | Protobuf plugin for existing .proto workflows |
| `tars2cpp`, `tars2node` | Unified compiler aliases |
| `tools/tars2python` | The C++ generator was removed. The Python wheel still provides `tars2py` and `tars2python` for tars.kernel. Use `--base-package` for qualified imports. Use `--runtime=legacy` with an older SDK for tars.__rpc |

[Sample IDL](../test/compat/p6/Sample.tars) · [Replay script](../test/compat/p6/run.sh)
