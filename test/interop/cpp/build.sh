#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
BUILD_DIR="${SCRIPT_DIR}/build"
GEN_DIR="${SCRIPT_DIR}/gen"

mkdir -p "${BUILD_DIR}" "${GEN_DIR}"

# 1. Resolve or build tarsc
if [[ -n "${TARSC_BIN:-}" ]]; then
    if [[ ! -x "${TARSC_BIN}" ]]; then
        echo "ERROR: TARSC_BIN='${TARSC_BIN}' is not executable" >&2
        exit 1
    fi
    TARSC="${TARSC_BIN}"
else
    TARSC="${BUILD_DIR}/tarsc"
    echo "[cpp/build] Building tarsc -> ${TARSC}"
    (cd "${REPO_ROOT}" && go build -o "${TARSC}" ./cmd/tarsc)
fi

# 2. Generate C++ headers from common.tars and complex.tars
echo "[cpp/build] Generating C++ headers into ${GEN_DIR}"
(
    cd "${REPO_ROOT}"
    "${TARSC}" -I test/interop --cpp_out=test/interop/cpp/gen \
        test/interop/common.tars test/interop/complex.tars
)

# 3. Locate TarsCpp headers and libraries
TARSCPP_ROOT="${TARSCPP_DIR:-/Users/huitaoyu/Desktop/TarsCpp}"
TARSCPP_INSTALL="/Users/huitaoyu/Desktop/TarsRust/target/interop-deps/tarscpp-install"

if [[ -d "${TARSCPP_ROOT}/util/include" && -d "${TARSCPP_ROOT}/servant" && -f "${TARSCPP_ROOT}/build/lib/libtarsservant.a" ]]; then
    TARS_INCLUDES=(-I"${TARSCPP_ROOT}/util/include" -I"${TARSCPP_ROOT}/servant")
    TARS_LIBDIR="${TARSCPP_ROOT}/build/lib"
elif [[ -d "${TARSCPP_INSTALL}/include" && -f "${TARSCPP_INSTALL}/lib/libtarsservant.a" ]]; then
    TARS_INCLUDES=(-I"${TARSCPP_INSTALL}/include")
    TARS_LIBDIR="${TARSCPP_INSTALL}/lib"
else
    echo "ERROR: Cannot find TarsCpp headers/libs under '${TARSCPP_ROOT}' or '${TARSCPP_INSTALL}'" >&2
    exit 1
fi

CXX="${CXX:-clang++}"
COMMON_FLAGS=(
    -std=c++17
    -fsigned-char
    -Wno-deprecated-declarations
    "${TARS_INCLUDES[@]}"
    -I"${GEN_DIR}"
)
COMMON_LIBS=(
    -L"${TARS_LIBDIR}"
    -ltarsservant
    -ltarsutil
    -liconv
    -lpthread
    -ldl
)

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
