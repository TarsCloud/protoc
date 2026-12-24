# Tars IDL compiler (tarsc)

[Homebrew, APT, WinGet and automatic releases](docs/release.md)

[中文](README.zh.md) · [Candidate installation and legacy CLI limits](docs/distribution.md) · [Migration and rollback (preview)](docs/migration.md) · [Codec conformance tests (Chinese)](test/conformance/README.md) · [Handbook regression tests (Chinese)](test/handbook/README.md)

[Building and using the C++ compatibility tools](docs/other-tools.md)

Use `tarsc --android_out=client:gen test/compat/p6/Sample.tars` for a lightweight Android RPC client.

[C, C#, Objective-C and Android codecs](docs/other-tools.md) · `tarsc --android_out=gen test/compat/p6/Sample.tars` generates model classes without RPC stubs.

Verify and extract the host ZIP, then run `./tarsc install --prefix "$HOME/.local"`. Installation, lock resolution and SDK assembly are built into the same executable without Python. See [installation and removal](docs/distribution.md).

Tars IDL Compiler written in Go — compiles `.tars` files into source code for 14
built-in targets (plus external plugins), built on a Google Protobuf
(`protoc`)-style compiler architecture.

## Overview

`tarsc` parses Tars IDL (`.tars`) files, resolves transitive `#include` graphs with
cycle detection and semantic validation into a linked `DescriptorPool`, and emits typed
code (struct / enum / const / interface / RPC proxy & servant) for any combination of
built-in backends and external `tarsc-gen-<name>` plugins in a single pass.

## Supported Languages

| Language     | CLI name     | Aliases             | File ext  |
|--------------|--------------|---------------------|-----------|
| Go           | `go`         | `golang`            | `.go`     |
| Java         | `java`       |                     | `.java`   |
| Kotlin       | `kotlin`     | `kt`                | `.kt`     |
| C++          | `cpp`        | `c++`               | `.h/.cpp` |
| Python       | `python`     | `py`                | `.py`     |
| TypeScript   | `typescript` | `ts`                | `.ts`     |
| Swift        | `swift`      |                     | `.swift`  |
| Rust         | `rust`       |                     | `.rs`     |
| C#           | `csharp`     | `cs`                | `.cs`     |
| Node.js      | `node`       | `nodejs`, `js`      | `.js`     |
| PHP          | `php`        |                     | `.php`    |
| Objective-C  | `objc`       | `oc`                | `.h/.m`   |

Run `tarsc --list-langs` to print this list at runtime.

## Installation

```bash
go build -o tarsc ./cmd/tarsc
```

Building from source requires Go 1.25+ for directory-relative file publication.

Use real directories and regular files for compiler outputs. The compiler rejects symbolic links along output paths, including archive and auxiliary files. For `--dependency_out`, spaces, `$` and `#` are escaped. If a filename contains unsupported Make syntax, rename the file or omit the dependency option. The optional `pb2tarscpp` plugin accepts portable relative `.proto` and `.protodevel` paths.

## Compiler Architecture (`pkg/compiler`)

`tarsc` follows Google Protobuf's `protoc` (`src/google/protobuf/compiler/`) design:

- **Frontend (`pkg/lexer`, `pkg/ast`, `pkg/parser`)**:
  - Preserves `SourceSpan` (file, start/end line & column) and leading/trailing doc
    comments on AST declarations.
  - Uses `SourceTree` / `DiskSourceTree` (supporting `virtual=disk` path mappings and
    shadowing detection) and `MemorySourceTree` for `#include` resolution with cycle
    detection, diamond deduplication, and multi-error/warning `ErrorCollector`.
- **Semantic Linker & Descriptors (`pkg/compiler/descriptor.go`, `pkg/compiler/sema.go`)**:
  - `Importer` + `DescriptorPool` loads input `.tars` files and transitive `#include`s
    in topological order, links `CustomType` references to concrete `*ast.Struct` or
    `*ast.Enum` symbols, and validates duplicate tags, duplicate symbols/enum members,
    undefined types, `key[...]` fields, and incompatible default values.
  - Lossless JSON `FileDescriptorSet` export/import via `--descriptor_set_out` and
    `--descriptor_set_in` (with `--include_imports` and `--include_source_info`).
- **Code Generation Framework (`pkg/compiler/generator.go`, `context.go`, `printer.go`)**:
  - Uniform `CodeGenerator` interface registered in `CommandLineInterface`
    (`cmd/tarsc/main.go`).
  - `GeneratorContext`: in-memory virtual filesystem with path-traversal security
    validation (rejecting `..` and absolute paths by default), `@@tarsc_insertion_point(NAME)`
    indentation-preserving splicing across generators/plugins sharing an output target,
    and atomic flush to either a directory or a `.zip` / `.jar` archive.
  - `Printer`: `io::Printer`-style indented writer with `$var$` template substitution.
- **External Plugin IPC (`pkg/compiler/plugin.go`)**:
  - Discovers `tarsc-gen-<name>` executables on `PATH` (or explicit
    `--plugin=[name=]<path>`), streaming JSON `CodeGeneratorRequest` on stdin and reading
    JSON `CodeGeneratorResponse` (including `insertion_point` patches) from stdout.

## CLI language (v1.1.2+)

`tarsc`, `tars2*` and `tarsmerge` check `--lang=en|zh`, `TARSC_LANG`, `LC_ALL`, `LC_MESSAGES` and `LANG` in order. If unset, Windows uses the user interface language and macOS uses the first preferred language. Chinese locales such as `zh_CN.UTF-8` and `zh_TW` select Simplified Chinese. Other locales, including `C` and `POSIX`, select English. File encoding and generated content stay unchanged. Set `TARSC_LANG=en` in scripts that match English diagnostics.

```sh
tarsc --lang=zh --help
tars2cpp --version --lang=en
```

## Usage

```text
tarsc [options] [@argfile] <tars files...>
```

### CLI Flags

| Flag | Description |
|------|-------------|
| `--<lang>_out=[opts:]<dir\|.zip\|.jar>` | `protoc`-style output for a built-in language or external plugin into a directory or `.zip`/`.jar` archive (repeatable) |
| `--<lang>_opt=<k=v,...>` | Append generator/plugin options for `<lang>` (repeatable) |
| `-o <lang>[:opts]:<dir>` | Classic output directive, fully backward compatible (repeatable) |
| `--out=<lang>[:opts]:<dir>` | Long form of `-o` |
| `-I <path>`, `--tars_path=<path>` | Include search path (repeatable; supports `;`-separated paths and `virtual=disk` mappings) |
| `--plugin=[name=]<path>` | Explicit external plugin executable path (otherwise auto-discovered as `tarsc-gen-<name>` in `PATH`) |
| `--descriptor_set_out=<file>` | Write linked JSON `FileDescriptorSet` to `<file>` |
| `--descriptor_set_in=<file>` | Load `FileDescriptorSet` JSON instead of parsing `.tars` source files (repeatable) |
| `--include_imports` | Include transitive `#include` files in `--descriptor_set_out` |
| `--include_source_info` | Preserve source spans and comments in `--descriptor_set_out` |
| `--manifest_out=<file>` | Write the generated code paths to a JSON manifest |
| `--compat=<tool>` | Select a legacy argument adapter as the first option (preview) |
| `--dependency_out=<file>` | Emit a Makefile-format dependency file listing primary and transitive `#include` inputs |
| `@<argfile>` | Expand CLI arguments from a response file (supports quoting and nested `@argfile` with cycle detection) |
| `--print_free_tags` | Print unused field tag ranges for every `struct` in the input files |
| `--fatal_warnings` | Treat warnings as fatal errors (exit non-zero) |
| `--unsafe_allow_out_dir_escape` | Allow generated file paths outside the target output directory (disabled by default) |
| `--java-package-prefix=<p>` | Legacy alias for `--java_opt=package_prefix=<p>` |
| `--java-package=<pkg>` | Legacy alias for `--java_opt=package=<pkg>` |
| `--java-mode=<mode>` | Legacy alias for `--java_opt=mode=<all\|servant\|client>` |
| `--java-servant` | Legacy alias for `--java_opt=mode=servant` |
| `-v`, `--verbose` | Verbose mode (show parse stats and per-step progress) |
| `--no-color` | Disable ANSI colors (also honored via `NO_COLOR` env var) |
| `--list-langs` | Print the supported built-in languages table |
| `--version` | Print version info |
| `--help`, `-h` | Print usage |

### Built-in Generator Options

- **Go (`--go_opt`)**: `module=<import-prefix>` (or `import_prefix=<prefix>`) for cross-file `#include` package imports.
- **Java (`--java_opt`)**: `package_prefix=<prefix>`, `package=<exact-pkg>`, `mode=all|client|servant`, `servant=true|false`.
- **Kotlin (`--kotlin_opt` / `--kt_opt`)**: `package_prefix=<prefix>`, `package=<exact-pkg>`, `mode=all|client|servant`, `coroutines=true|false` (default `true`).

### Examples

Generate Kotlin, Java, Go, C++, and Rust in one pass (`protoc`-style):

```bash
tarsc -I test/interop \
  --go_out=module=example.com/gen:./gen/go \
  --java_out=package_prefix=com.example.:./gen/java \
  --kotlin_out=package_prefix=com.example.,mode=all,coroutines=true:./gen/kotlin \
  --cpp_out=./gen/cpp \
  --rust_out=./gen/rust \
  test/interop/common.tars test/interop/complex.tars
```

Write generated code directly to a `.jar` or `.zip` archive:

```bash
tarsc -I test/interop \
  --kotlin_out=package_prefix=com.example.:./dist/interop-kt.jar \
  test/interop/common.tars test/interop/complex.tars
```

Classic `-o` syntax (including aliases such as `kt`, `ts`, `py`, `cs`):

```bash
tarsc -o kt:./gen/kotlin -o rust:./gen/rust -o go:./gen/go hello.tars
```

Export a `FileDescriptorSet` and generate from it later, or inspect free struct tags and Makefile dependencies:

```bash
# Export full descriptor set with imports and source info
tarsc -I ./protocols --descriptor_set_out=schema.json --include_imports --include_source_info service.tars

# Generate code directly from the descriptor set
tarsc --descriptor_set_in=schema.json --go_out=./gen/go

# Emit Makefile dependencies, print unused struct tags, and fail on warnings
tarsc -I ./protocols --dependency_out=build/service.d --print_free_tags --fatal_warnings --cpp_out=./gen/cpp service.tars

# Load flags and input files from a response file
tarsc @build/tarsc.args
```

### External Plugins & Insertion Points

Any `--<name>_out=[opts:]<target>` whose `<name>` is not a built-in generator invokes
an external plugin executable (`tarsc-gen-<name>` on `PATH`, or `--plugin=<name>=<path>`):

```bash
tarsc --plugin=custom=./bin/tarsc-gen-custom \
  --custom_out=indent=2:./gen/custom \
  service.tars
```

Plugins receive JSON `CodeGeneratorRequest` (`file_to_generate`, `parameter`,
`tars_file`, `compiler_version`) on stdin and write JSON `CodeGeneratorResponse`
(`error`, `supported_features`, `file[]`) to stdout.

When multiple generators or plugins target the same output directory or archive, a
downstream plugin can splice code into an upstream generated file containing a
`@@tarsc_insertion_point(NAME)` marker by setting `insertion_point: "NAME"` on its
response file entry; `GeneratorContext` splices the content above the marker while
preserving indentation.

## Tars IDL Syntax

### Primitive Types

`bool`, `byte` / `char`, `short`, `int`, `long`, `float`, `double`, `string`.
The `unsigned` modifier is supported for `byte`, `short`, `int`.

### Container Types

- `vector<T>` — dynamic array (`vector<byte>` encodes as Tars `SimpleList`)
- `map<K, V>` — key-value map (supports nested containers such as `map<int, vector<string>>`)

### User-Defined Types

```tars
module MyModule
{
    enum Status
    {
        OK = 0,
        ERROR = 1
    };

    const int MAX_SIZE = 1024;

    struct User
    {
        0 require int    id;
        1 require string name;
        2 optional int   age   = 0;
        3 optional Status status = OK;
    };
    key[User, id];

    interface UserService
    {
        User getUser(routekey int id);
        void createUser(User user);
        int  update(int id, User user, out User result);
    };
};
```

### Field & Parameter Modifiers

- `require` — field must always be encoded/decoded
- `optional` — field may be absent; default value supported
- `out` — output parameter (interface methods only)
- `routekey` — routing-key parameter hint (interface methods only)
- `key[Struct, field1, ...]` — keyed equality / ordering declaration

## What Each Generator Produces

The table describes generator features. See the [tested runtime matrix and limitations](docs/distribution.md) before migrating.

| Language     | Client (Prx) | Server (Servant) | Async / Coroutines | Notes                                                                 |
|--------------|:------------:|:----------------:|:------------------:|-----------------------------------------------------------------------|
| Go           | ✓            | ✓                | ✓                  | One `.go` file per namespace; `--go_opt=module=<prefix>` for includes |
| Java         | ✓            | ✓                | ✓                  | TarsJava 2.0 zero-reflection static RPC; one `.java` file per type    |
| Kotlin       | ✓            | ✓                | ✓ (Coroutines)     | TarsJava 2.0 JVM interop: `data class`, `Prx`/`PrxProxy`/`Callback`, `suspend fun <op>Async`, `Servant`/`ServantDispatcher` |
| C++          | ✓ | ✓ | ✓ | Callback and Promise declarations covered by the C++ fixture |
| Python       | ✓ | ✓ | ✓ | TarsPython kernel, synchronous calls and async callbacks |
| TypeScript   | ✓            | ✓                | —                  | Splits into `types.ts`, `client.ts`, `server.ts`, `index.ts`          |
| Swift | Generated | Generated | Generated | Foundation Codable models tested. RPC requires TarsKit |
| Rust         | ✓            | ✓                | ✓ (`async_trait`)  | Full `tars-rs` async `Proxy`, `Servant`, and zero-dep JSON v5 codec   |
| C# | Local | Local | Task | Per-module codec, proxy and servant. Network transport supplied by caller |
| Node.js      | ✓            | ✓                | —                  | tars2node mode generates CommonJS proxies, servants or shared types                                                     |
| PHP          | ✓            | ✓                | —                  | Composer mode generates PSR-4 classes and Servant.php                                                    |
| Objective-C | Stub | Protocol | — | Foundation models tested. RPC remains unverified |

### Rust Generator Status

The Rust backend (`pkg/generator/rust/generator.go` and `pkg/generator/rust/json_codegen.go`)
emits complete, compile-ready code targeting the **`tars-rs` / `TarsRust`** workspace crates
(`tars-core`, `tars-protocol`, `tars-rpc`, `tars-transport`):

- **Structs & Enums**: `pub struct` implementing `TarsStruct`, `TarsEncode`, `TarsDecode`,
  `Default`, plus keyed `PartialEq`/`Eq`/`Hash` when `key[...]` is declared; `pub enum`
  with `#[repr(i32)]`, `Default`, `From<i32>`, and Tars TLV/JSON codecs; `pub const` items.
- **Async Client Proxy**: `pub struct <Iface>Proxy` wrapping `Arc<ServantProxy>` with full
  `async fn` RPC methods (Tars binary encoding/decoding, `out` parameters returned as tuples,
  `routekey` hash propagation, and `tars_ping` via `proxy()`).
- **Async Server Servant**: `#[async_trait] pub trait <Iface>` and
  `pub struct <Iface>Servant<T: <Iface>>` implementing `ServerProtocolHandler` for
  end-to-end server dispatch (including `tars_ping`, `TARS_VERSION`, and `JSON_VERSION`).
- **Zero-Dependency JSON v5 Codec**: Built-in `mod __tars_json` emitter supporting Tars
  JSON v5 (`consts::JSON_VERSION = 5`) without requiring `serde` or `serde_json` in the
  consumer's `Cargo.toml`.

## Cross-Language Interop Test Suite (`test/interop/`)

Run `./build.sh test-interop --extended` for the [8×8 RPC matrix](test/interop/extended/README.md). Python, PHP, Node.js and TypeScript participate as both clients and servers. All 64 directions run ping and the ten business methods. Add `--kotlin` for Kotlin/JVM on both sides (9×9), or `--kotlin --android` to include an Android ART client as well (10×9).

Use `--push` for [server-initiated notifications](test/interop/PUSH.md). Each pair exchanges a typed notification and its ordinary RPC response on one TCP connection. A separate Go test interleaves 32 pushes with 32 replies per server, then exercises ping, reconnect, explicit resubscription and unsubscribe.

Append `--behavior` to exercise generated Go proxies against each selected server. Six checks per server cover business and transport errors, unknown methods, late responses, one-way calls, out-of-order replies and schema evolution. The nine-server run writes 54 results to `test/interop/.logs/behavior.tsv` separately from the normal client matrix. Local dispatch, schema and optional field checks appear in `behavior.log`.

`test/interop/` defines a 3-level nested, 10-RPC cross-language interoperability suite
across **C++ (`TarsCpp`)**, **Go (`TarsGo`)**, **Rust (`TarsRust`)**, and **Java (`TarsJava 2.0`)**
— verifying all **16/16** client-to-server combinations strictly from `tarsc`-generated code:

- **IDL**: [`test/interop/common.tars`](test/interop/common.tars) (`InteropCommon`) +
  [`test/interop/complex.tars`](test/interop/complex.tars) (`InteropTest`, `#include "common.tars"`).
- **Coverage**: 3-level nested structs (`RootEnvelope` → `MiddleRecord` → `LeafDetail`),
  all signed & `unsigned` scalar types, binary `vector<byte>` (`SimpleList`), nested
  `map<int, vector<string>>` & `map<string, Struct>`, enums & constants, optional defaults
  vs explicit zero/custom overrides, `key[...]`, `routekey`, `void` + `out` parameters,
  cross-file `#include` types, and `tars_ping`.
- **Specification**: [`test/interop/INTEROP_PLAN.md`](test/interop/INTEROP_PLAN.md).
- **Ports**: C++ `:19101`, Go `:19102`, Rust `:19103`, Java `:19104`
  (servant `InteropTest.ComplexServer.ComplexObj`).

Prepare the [pinned runtimes and baseline](test/compat/README.md)
([中文](test/compat/README.zh.md)) before running the matrix:

```bash
./test/interop/run_4x4.sh
```

`run_4x4.sh` uses `TARSC_EXECUTABLE` or `TARSC_BIN` when supplied, otherwise builds `tarsc`. It runs `build.sh` for all four languages, starts all four
standalone servers (logging to `test/interop/.logs/`), waits for TCP readiness on ports
`19101`–`19104`, executes all 16 `client -> server` runs, prints a 4x4 PASS/FAIL matrix
with timings, and cleans up all server processes on exit.

## Project Structure

```text
protoc/
├── cmd/tarsc/
│   ├── main.go              # CLI entry point registering all 14 built-in generators
│   └── main_test.go         # End-to-end CLI tests across all 14 targets
├── pkg/
│   ├── ast/                 # AST nodes, SourceSpan, doc comments, resolved type links
│   ├── lexer/               # Lexical analyzer with spans & comment capture
│   ├── parser/              # Parser (.tars → AST), SourceTree, ErrorCollector
│   ├── compiler/            # protoc-style core: CLI, Importer, DescriptorPool, sema,
│   │                        # CodeGenerator, GeneratorContext, Printer, plugin IPC
│   └── generator/
│       ├── cpp/
│       ├── csharp/
│       ├── golang/
│       ├── java/
│       ├── kotlin/          # Modular Kotlin generator (adapter, types, client, server, helpers)
│       ├── node/
│       ├── objc/
│       ├── php/
│       ├── python/
│       ├── rust/            # Async tars-rs Proxy/Servant + zero-dep JSON v5 codec
│       ├── swift/
│       └── typescript/
├── internal/utils/
├── test/
│   ├── example.tars         # Example IDL
│   └── interop/
│       ├── common.tars      # Shared cross-module interop IDL
│       ├── complex.tars     # 3-level, 10-RPC interop IDL
│       ├── INTEROP_PLAN.md  # Deterministic 4x4 interop spec
│       ├── run_4x4.sh       # RPC runner for 4×4, 8×8 and extra client rows
│       ├── cpp/             # TarsCpp interop server & client
│       ├── go/              # TarsGo interop server & client
│       ├── rust/            # TarsRust interop server & client
│       └── java/            # TarsJava 2.0 interop server & client
└── go.mod
```

## License

BSD 3-Clause License — see the root TarsCpp project for full license text.

## Contributing

Pull requests are welcome. When adding or extending a generator, please update the
tables in [Supported Languages](#supported-languages) and
[What Each Generator Produces](#what-each-generator-produces) so the README keeps
reflecting reality.

Use `--compat=tars2go` for existing TarsGo layouts and `--compat=tars2py --dir=Test` for flat Python output. See the [Go and Python RPC checks](test/compat/README.md).

Use `--compat=tars2node --client` for Node projects. Add `--ts` for TypeScript. PHP projects retain the Composer entry point. See [P5 checks](test/compat/README.md).

[C#, Swift, Objective-C and independent tools (preview)](docs/other-tools.md)
