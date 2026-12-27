# Replaying the compiler baseline

[中文](README.zh.md) · [RPC cases](../interop/INTEROP_PLAN.md) · [CI](../../.github/workflows/compat.yml)

Use a clean workspace with sibling directories `protoc`, `cpp`, `go`, `java`, `rust`, `tup` and
the nested `cpp/servant/protocol`. [runtimes.lock](runtimes.lock) lists the directory,
GitHub repository and commit for every reference dependency. The CI checkout step
shows how to populate an empty workspace. Run the following from its root with
Bash, Python 3.9+, Go 1.25, CMake, a C++17 compiler, stable Rust/Cargo and JDK 21.
Set JAVA_HOME to the JDK. The automated job targets macOS.

```bash
cmake -S cpp -B cpp/build -DONLY_LIB=ON -DCMAKE_BUILD_TYPE=Release \
  -DTARS_MYSQL=OFF -DTARS_SSL=OFF -DTARS_GZIP=OFF
cmake --build cpp/build --target tarsservant --parallel 3
(cd java && ./gradlew :examples:tars-native-server:installDist)
(cd protoc && go test ./... && bash test/compat/test-env.sh)
export TARSC_EXECUTABLE="$(mktemp -d)/tarsc"
(cd protoc && go build -trimpath -o "$TARSC_EXECUTABLE" ./cmd/tarsc)
python3 protoc/test/compat/baseline.py --compiler "$TARSC_EXECUTABLE"
bash protoc/test/compat/test_cpp.sh
bash protoc/test/interop/run_4x4.sh
```

For a prebuilt candidate, set TARSC_EXECUTABLE to its absolute path and omit the
compiler build. The matrix also accepts TARSC_BIN. Conflicts or invalid paths fail
without fallback. If neither is set, the runner builds one temporary compiler.
The Go client and reference generators still need Go. Allow the first build to
fetch dependencies. Cargo uses its committed lockfile. For cached builds set
CARGO_NET_OFFLINE=true and use Gradle's --offline flag.

The baseline checks Git revisions when available and labels archives unverified.
Use --workspace for a separate reference tree and --cpp-tool for a matching
out-of-tree tars2cpp. For the matrix, TARSCPP_INSTALL selects an installed SDK
ahead of TARSCPP_DIR (default cpp). TARSCPP_SSL_LIBDIR can point at static SSL
libraries. TARSJAVA_CP overrides the installDist jars under TARSJAVA_DIR (default
java). Use absolute paths. Reserve loopback ports 19101–19104 and 19202.

* `test/compat/.logs/baseline.json` records tool and IDL hashes, commands, exits and
  output trees. The Rust [typed push callback change](rust-push-sha256.json) is pinned by SHA-256 for both outputs. Rust now uses zero for implicit enum defaults. All 58 Java files have [exact reference and candidate hashes](java-optional-sha256.json) including the new source IDs. Only eight also differ in their optional fields (BIN-15 and BIN-18). Run `./build.sh test-codec --langs=cpp,go,java,rust` in protoc for the pinned matrix. The default [fourteen-target suite](../conformance/README.md) also needs TarsPython, phptars, Node.js, TypeScript, Kotlin/JVM, the TUP SDK, a C99 compiler, Mono with Roslyn and macOS with Foundation and Swift 5.7 or later. C++ requires matching paths
  and rejects newly missing declaration names beyond [known gaps](cpp-known-gaps.json).
  Read cpp.diff and the declaration snapshots. This textual check does not establish
  C++ signature, ABI or callback compatibility. Shrink the exception list when fixes land.
* `test/interop/.logs/` contains compiler.log, build logs, individual RPC logs and
  matrix.tsv. Each pair requires a zero exit and the exact success marker for its
  target. Require 16 distinct passing pairs and a successful runner exit. Archive
  results before another run. A passing matrix covers the shared fixture only.

## Offline project checks

Run from protoc with adjacent java and rust checkouts containing P2 changes. Prepare JDK 21, Bash, the Gradle wrapper distribution, Rust and cached Gradle and Cargo dependencies. Separate from pinned P0 revisions, this checks Java Core generation and compilation, three Gradle modes, Kotlin loopback RPC, Rust builds, incremental skips and invalid overrides. Go can be removed from PATH.

```bash
set -e
compiler=$(./dist/tarsc resolve --lock dist/tarsc.lock --assets dist)
export TARSC_EXECUTABLE="$compiler"
bash test/compat/test_projects.sh
```

## C++ generator and SDK

`test_cpp.sh` compiles all 22 candidate headers against the legacy SDK and runs the same ConfigF callback test against both generators. Use the original `TARS2CPP_REFERENCE` as the control. The declaration exception list is empty. Checks cover decode errors, response contexts, promises, coroutine callbacks, key ordering and proxy signatures.

In a separate TarsCpp checkout with the CMake changes, use a fresh build directory and disable TLS, MySQL and gzip as above. Also configure `-DTARSC_EXECUTABLE="$TARSC_EXECUTABLE" -DCMAKE_INSTALL_PREFIX="$prefix"` with a fresh absolute prefix. Run the following from the workspace root. Keep DESTDIR set for installation because the legacy protocol project also writes files outside the chosen prefix.
```bash
set -e
cmake --build cpp/build --target tarsservant FRAMEWORK-PROTOCOL --parallel 3
stage=$(mktemp -d)
for part in util servant tools/tars2cpp; do
    DESTDIR="$stage" cmake --install "cpp/build/$part"
done
mv "$stage$prefix" "$stage/sdk moved"
TARSCPP_INSTALL="$stage/sdk moved" bash protoc/test/compat/test_cpp_sdk.sh
```

## P4 local Go and Python checks

Start at the workspace root with updated go and python checkouts, a candidate in protoc/dist, Python development headers and a P3 TarsCpp SDK built with TARS_STD_SHARED_PTR=ON. Set TARSCPP_INSTALL to the SDK directory containing makefile/tars-tools.cmake. Initial builds may download pybind11 and Go dependencies.

```bash
set -e
: "${TARSCPP_INSTALL:?Set the absolute path to the shared-pointer SDK}"
work=$(mktemp -d)
unset TARSC_BIN
compiler=$(protoc/dist/tarsc resolve --lock protoc/dist/tarsc.lock --assets protoc/dist)
export TARSC_EXECUTABLE="$compiler"
python3 -m venv "$work/venv"
source "$work/venv/bin/activate"
python -m pip install setuptools wheel
cmake -S python -B "$work/build" -DPython3_EXECUTABLE="$VIRTUAL_ENV/bin/python" \
  -DTARS_INSTALL_PATH:PATH="$TARSCPP_INSTALL" -DTARS_MYSQL=OFF -DTARSC_EXECUTABLE="$compiler"
cmake --build "$work/build" --target whl --parallel 4
python -m pip install "$work/build"/release/content/*.whl
python protoc/test/compat/test_go_python.py
```

The temporary projects use local TarsGo and drop two unused protobuf dependencies from the Tars2Go copy. The script installs the launcher, compares Make and go generate output, runs Go Echo and checks Python Hello sync, async and error responses. To verify the bundled tool, unset TARSC_EXECUTABLE and run `tars2python --dir=Test Hello.tars` in a copy of HelloServer.

## P5 Node, Web and PHP checks

Run at the workspace root with matching candidate assets for each host. Update web, nodejs/nodetools-cli, nodejs/rpc, php and its nested repositories. The two tests can run independently. PHP requires Composer, CLI, pcntl, sockets and phptars. Tests used PHP 8.2 on Linux arm64 with -fsigned-char for the extension. The example implementation and TARSProtocol run over loopback TCP with TARS and TUP without Swoole. The macOS arm64 Node check covers both proxy scripts, handwritten files, scaffolds, TS types and both clients.

```sh
set -e
compiler=$(protoc/dist/tarsc resolve --lock protoc/dist/tarsc.lock --assets protoc/dist)
export TARSC_EXECUTABLE="$compiler"
export NODE_TEST_ROOT=$(mktemp -d)
npm install --prefix "$NODE_TEST_ROOT" --ignore-scripts --no-audit --no-fund @tars/rpc@2.0.17 @tars/stream@2.1.2 typescript@5.9.3 @types/node@20
python3 -B protoc/test/compat/test_node.py
sh protoc/test/compat/test_php.sh
```

## P6

[C#, Swift, Objective-C and independent tools (preview)](../../docs/other-tools.md) · [Sample.tars](p6/Sample.tars) · [run.sh](p6/run.sh)

## P7 mixed generators and cross-language calls

[Results and limitations](../../docs/release-notes.md) · [Migration and rollback](../../docs/migration.md)

Run each group from the workspace root using the baseline setup, P4 virtual environment and P5 npm prefix above. Set TARSC_EXECUTABLE to a verified absolute host path. Set LEGACY_TARS2PY to the original generator built without an override. Use genuine legacy C++ and Node tools as well. Run the last group on the PHP host with its extension and matching Go binaries.

```bash
set -e
unset TARSC_BIN
export LEGACY_TARS2CPP="$PWD/cpp/build/bin/tars2cpp"
python3 -B protoc/test/compat/test_mixed.py

export P7_MIXED=1
export LEGACY_TARS2PY="${LEGACY_TARS2PY:?Set the original tars2py path}"
python -B protoc/test/compat/test_go_python.py
export LEGACY_TARS2NODE="$PWD/cpp/build/bin/tars2node"
python -B protoc/test/compat/test_node.py
python -B protoc/test/compat/test_peers.py

export GO_PEER_DIR="$(mktemp -d)/peer"
python3 -B protoc/test/compat/test_peers.py --build-go "$GO_PEER_DIR"
P7_MIXED=1 sh protoc/test/compat/test_php.sh
```

With the C++ environment above, use two distinct trusted builds. The offline rehearsal installs, switches and restores in a temporary directory, compares digests and hello.h and reruns both C++ directions. The second argument defaults to protoc/dist.

```bash
bash protoc/test/compat/test_rollback.sh "$PREVIOUS_DIST" protoc/dist
```

## P8 offline release trees

[Distribution](../../docs/distribution.md) · [Java and Rust tests](test_sdk_defaults.py)

Run from the workspace root. Java and Rust reference tools and their corpus come from Git objects pinned in runtimes.lock. For shallow or archive checkouts, fetch the pinned commits in separate repositories and set TARSC_REFERENCE_ROOT to the directory containing java and rust. C++ requires a separate locked legacy build.

Run groups on their respective hosts with cached Gradle and Cargo dependencies and the P5 npm prefix above. Activate a virtual environment containing the new bundled Python wheel for Go and Python. Use the Linux PHP environment for PHP. The explicit path is for direct comparisons. The scaffold, Web and PHP SDK checks clear overrides.

```bash
set -e
unset TARSC_EXECUTABLE TARSC_BIN P7_MIXED
work=$(mktemp -d)
python3 -B protoc/test/compat/test_sdk_defaults.py protoc/dist
protoc/dist/tarsc bundle --lock protoc/dist/tarsc.lock --assets protoc/dist --prefix "$work"
export TARSC_TEST_SDK="$work/tarsc-sdk"
go run go/tars/tools/tars2go/release/stage.go "$TARSC_TEST_SDK" "$work/tars2go"
TARSC_CACHE_DIR="$work/cache" TARSC_TEST_GO_MODULE="$work/tars2go" python -B protoc/test/compat/test_go_python.py

compiler=$(protoc/dist/tarsc resolve --lock protoc/dist/tarsc.lock --assets protoc/dist)
export TARSC_EXECUTABLE="$compiler"
python3 -B protoc/test/compat/test_node.py
sh protoc/test/compat/test_php.sh
```

## Historical callers

Run from the workspace root. Select languages as needed. Missing dependencies fail the selected tests. Use Node.js 22, Python 3, PHP CLI, .NET 8 and the Java and Rust setup above. Set ANDROID_CODEC_JAR to an absolute tars-codec jar path to use the standalone codec. Python, PHP and C# use SDK doubles to check signatures and local behavior. test_cpp.sh links historical service code against TarsCpp and exercises JSON dispatch.

```bash
export NODE_TEST_ROOT="$(mktemp -d)"
npm install --prefix "$NODE_TEST_ROOT" --ignore-scripts --no-audit --no-fund @tars/rpc@2.0.17 @tars/stream@2.1.2 typescript@5.9.3 @types/node@20
bash protoc/test/compat/test_historical.sh node python php csharp
bash protoc/test/compat/test_historical.sh android rust
```

Run `bash protoc/test/compat/test_p2.sh` from the workspace root, optionally selecting a subset of `java kotlin go c`. Java and Android check wire bytes, strings, enums and missing fields. Kotlin compiles clients, services and models and runs a caller. Go checks object reuse. C checks duplicate enum names and header order. Kotlin uses the compiler in the Gradle distribution downloaded by TarsJava. Override KOTLIN_COMPILER_LIB with the Gradle lib directory or KOTLIN_JAVA with the java executable for the compiler.

## Original SDKs and candidate launchers

From the workspace root, build with `(cd protoc && bash build.sh dist)`. With the npm prefix above, run `bash protoc/test/compat/test_candidate_launchers.sh "$PWD/protoc/dist"`. This installs the candidate into isolated Go and Web caches using temporary copies of the launchers and lock. It exercises Make, go generate, Web proxy scripts and npm templates, then compiles callers and runs RPC. CI pins the projects in [launchers.lock](launchers.lock).

Set TARSC_EXECUTABLE to an absolute compiler path and LEGACY_BIN to the independent tools directory. Run `python3 protoc/test/compat/test_sdk_layout.py` for the 23 historical Android, C#, Python and PHP path comparisons. Run `bash protoc/test/compat/test_legacy_sdk.sh csharp` for .NET 8 with real Tup.Tars sources and a Wup namespace alias, or supply the original assembly as WUP_SDK_DLL. The android target requires ANDROID_AGENT_CP for the original Agent SDK.

Use `bash tup/export-legacy.sh /tmp/tup-legacy` with a new destination in an isolated environment. Set TARS_LEGACY_PYTHON_PATH and TARS_LEGACY_PHP_PATH to its tup-python and tup-php directories. Run `bash protoc/test/compat/test_legacy_sdk.sh python php` with Python 2.7, enum34 and PHP 7.4. Override the interpreters with TARS_LEGACY_PYTHON_BIN and TARS_LEGACY_PHP_BIN. With both legacy Python variables exported, the [RPC matrix](../interop/extended/README.md) adds a Python 2 proxy call per server under `--protocols`. The archived PHP target generates codecs only.
