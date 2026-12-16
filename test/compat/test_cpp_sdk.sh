#!/usr/bin/env bash
# Run against an installed SDK after moving its prefix. All build outputs are temporary.
set -euo pipefail
: "${TARSCPP_INSTALL:?Set TARSCPP_INSTALL to the relocated SDK prefix}"
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
src="$tmp/client and server"
mkdir "$src"
cp "$here"/../interop/{common,complex}.tars "$here"/../interop/cpp/{client,server}.cpp "$src/"
cat > "$src/CMakeLists.txt" <<'CMAKE'
cmake_minimum_required(VERSION 3.20)
project(sdk_test LANGUAGES CXX)
include("$ENV{TARSCPP_INSTALL}/makefile/tars-tools.cmake")
gen_tars(bindings)
foreach(app client server)
    add_executable(${app} ${app}.cpp)
    add_dependencies(${app} bindings)
    target_compile_features(${app} PRIVATE cxx_std_17)
    target_link_libraries(${app} PRIVATE "${LIB_TARS_SERVANT}" "${LIB_TARS_UTIL}" pthread ${CMAKE_DL_LIBS})
    if(APPLE)
        target_link_libraries(${app} PRIVATE iconv)
    endif()
endforeach()
CMAKE
unset TARSC_BIN TARSC_EXECUTABLE
cmake -S "$src" -B "$tmp/installed"
cmake --build "$tmp/installed" --parallel 2
test -x "$tmp/installed/bin/client" && test -x "$tmp/installed/bin/server" || exit 1
cmake -S "$src" -B "$tmp/explicit" -DTARSC_EXECUTABLE="$TARSCPP_INSTALL/tools/tars2cpp"
cmake --build "$tmp/explicit" --target bindings
touch "$tmp/marker"
sleep 1
touch "$src/common.tars"
cmake --build "$tmp/explicit" --target bindings
[[ "$src/complex.h" -nt "$tmp/marker" ]]
sleep 1
touch "$tmp/marker"
cmake --build "$tmp/explicit" --target bindings
[[ "$tmp/marker" -nt "$src/complex.h" ]]
echo "Relocated SDK client, server and incremental checks passed"
