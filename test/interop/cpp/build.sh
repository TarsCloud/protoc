#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
BUILD_DIR="${SCRIPT_DIR}/build"
GEN_DIR="${SCRIPT_DIR}/gen"

mkdir -p "${BUILD_DIR}" "${GEN_DIR}"

source "$SCRIPT_DIR/../env.sh"

# 2. Generate C++ headers from common.tars and complex.tars
echo "[cpp/build] Generating C++ headers into ${GEN_DIR}"
(
    if [[ ${1:-} == --legacy ]]; then
        : "${2:?Provide an absolute tars2cpp path}"
        cd "$SCRIPT_DIR/.."
        exec "$2" --with-tars --dir="$GEN_DIR" common.tars complex.tars
    fi
    resolve_compiler "$SCRIPT_DIR/build/tarsc"
    cd "${REPO_ROOT}"
    "$TARSC_BIN" -I test/interop --cpp_out=test/interop/cpp/gen \
        test/interop/common.tars test/interop/complex.tars
)

# 3. Locate TarsCpp headers and libraries
resolve_cpp
CXX="${CXX:-c++}"
COMMON_FLAGS=(
    -std=c++17
    -fsigned-char
    -Wno-deprecated-declarations
    "${TARS_INCLUDES[@]}"
    -I"${GEN_DIR}"
)
# Match the ABI of a shared SDK build used by both C++ and TarsPython.
if [[ ${TARS_STD_SHARED_PTR:-OFF} == ON ]]; then COMMON_FLAGS+=(-DTARS_STD_SHARED_PTR); fi
if [[ ${RPC_PUSH:-0} == 1 ]]; then COMMON_FLAGS+=(-DINTEROP_PUSH); fi
COMMON_LIBS=(
    -L"${TARS_LIBDIR}"
    -ltarsservant
    -ltarsutil
    -lpthread
    -ldl
)

ssl_dir="${TARSCPP_SSL_LIBDIR:-$TARS_LIBDIR/../thirdparty/lib}"
if [[ -f "$ssl_dir/libssl.a" ]]; then
    COMMON_LIBS+=("$ssl_dir/libssl.a" "$ssl_dir/libcrypto.a" -lz)
fi
if [[ "$(uname -s)" == Darwin ]]; then COMMON_LIBS+=(-liconv); fi

echo "[cpp/build] Compiling complex_server -> ${BUILD_DIR}/complex_server"
"${CXX}" "${COMMON_FLAGS[@]}" \
    "${SCRIPT_DIR}/server.cpp" \
    "${COMMON_LIBS[@]}" \
    -o "${BUILD_DIR}/complex_server"

echo "[cpp/build] Compiling complex_client -> ${BUILD_DIR}/complex_client"
"${CXX}" "${COMMON_FLAGS[@]}" \
    "${SCRIPT_DIR}/client.cpp" \
    "${COMMON_LIBS[@]}" \
    -o "${BUILD_DIR}/complex_client"

echo "[cpp/build] Done."
