# tarsc-go

Tars IDL Compiler written in Go — compiles `.tars` files into source code for 12
built-in target languages (plus external plugins), built on a Google Protobuf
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

Requires Go 1.21+.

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

All generators produce type definitions (struct / enum / const). On top of that:

| Language     | Client (Prx) | Server (Servant) | Async / Coroutines | Notes                                                                 |
|--------------|:------------:|:----------------:|:------------------:|-----------------------------------------------------------------------|
| Go           | ✓            | ✓                | ✓                  | One `.go` file per namespace; `--go_opt=module=<prefix>` for includes |
| Java         | ✓            | ✓                | ✓                  | TarsJava 2.0 zero-reflection static RPC; one `.java` file per type    |
| Kotlin       | ✓            | ✓                | ✓ (Coroutines)     | TarsJava 2.0 JVM interop: `data class`, `Prx`/`PrxProxy`/`Callback`, `suspend fun <op>Async`, `Servant`/`ServantDispatcher` |
| C++          | ✓            | ✓                | ✓                  | TarsCpp `.h` header (merges namespaces per `.tars` file cleanly)      |
| Python       | ✓            | ✓                | ✓                  | Single module file                                                    |
| TypeScript   | ✓            | ✓                | —                  | Splits into `types.ts`, `client.ts`, `server.ts`, `index.ts`          |
| Swift        | ✓            | ✓                | ✓                  | Swift `async`/`await` based                                           |
| Rust         | ✓            | ✓                | ✓ (`async_trait`)  | Full `tars-rs` async `Proxy`, `Servant`, and zero-dep JSON v5 codec   |
| C#           | ✓            | ✓                | ✓                  | Single `.cs` file                                                     |
| Node.js      | ✓            | ✓                | —                  | Single `.js` file                                                     |
| PHP          | ✓            | ✓                | —                  | Single `.php` file                                                    |
| Objective-C  | ✓            | ✓                | —                  | `.h` + `.m` pair                                                      |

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

## 4x4 Cross-Language Interop Test Suite (`test/interop/`)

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

Run the full 4x4 build and 16-pair matrix:

```bash
./test/interop/run_4x4.sh
```

`run_4x4.sh` builds `tarsc`, runs `build.sh` for all four languages, starts all four
standalone servers (logging to `test/interop/.logs/`), waits for TCP readiness on ports
`19101`–`19104`, executes all 16 `client -> server` runs, prints a 4x4 PASS/FAIL matrix
with timings, and cleans up all server processes on exit.

## Project Structure

```text
tarsc-go/
├── cmd/tarsc/
│   ├── main.go              # CLI entry point registering all 12 built-in generators
│   └── main_test.go         # End-to-end CLI tests across all 12 languages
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
│       ├── run_4x4.sh       # 4x4 build & 16-pair matrix test runner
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
