#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
source "$here/../interop/env.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
resolve_compiler "$tmp/tarsc"
resolve_cpp
cpp="${TARSCPP_DIR:-$WORKSPACE/cpp}"
protocol="$cpp/servant/protocol"
inc="$protocol/servant;$protocol/framework;$protocol/tup"
mkdir "$tmp"/{legacy,unified}
for idl in "$protocol"/*/*.tars; do
    "$TARSC_BIN" -I "$inc" -o "cpp:$tmp/unified" "$idl" >/dev/null
    printf '#include "%s.h"\n' "$(basename "$idl" .tars)" >>"$tmp/all.cpp"
done
"$TARSC_BIN" --compat=tars2cpp --with-tars --header=servant --dir="$tmp/prefix" \
    "$protocol/servant/QueryF.tars"
grep -q '^#include "servant/EndpointF.h"' "$tmp/prefix/QueryF.h"
for name in ConfigF StatF; do
    "${TARS2CPP_REFERENCE:-$cpp/build/bin/tars2cpp}" --with-tars --include="$inc" \
        --dir="$tmp/legacy" "$protocol/servant/$name.tars"
done
flags=(-std=c++17 -fsigned-char -Wno-deprecated-declarations)
libs=(-L"$TARS_LIBDIR" -ltarsservant -ltarsutil -lpthread -ldl)
if [[ "$(uname -s)" == Darwin ]]; then libs+=(-liconv); fi
"${CXX:-c++}" "${flags[@]}" -I"$tmp/unified" "${TARS_INCLUDES[@]}" -fsyntax-only "$tmp/all.cpp"
for version in legacy unified; do
    "${CXX:-c++}" "${flags[@]}" -I"$tmp/$version" "${TARS_INCLUDES[@]}" \
        "$here/cpp_callbacks.cpp" "${libs[@]}" -o "$tmp/$version-test"
    "$tmp/$version-test"
    echo "$version C++ callbacks passed"
done

# Exercise the legacy XML API with the SDK and compile the proxy against
# SDKs that no longer expose tars_setMasterFlag.
mysql_include="${TARS_MYSQL_INCLUDE:-$cpp/build/src/mysql/include}"
opts=(--tarsMaster '--xml=[echo,ping*]')
if [[ -f "$mysql_include/mysql.h" ]]; then
    opts+=(--sql)
    flags+=(-I"$mysql_include" -DTEST_TARS_SQL)
fi
"$TARSC_BIN" --compat=tars2cpp "${opts[@]}" --dir="$tmp/extras" "$here/p6/Sample.tars"
"${CXX:-c++}" "${flags[@]}" -I"$tmp/extras" "${TARS_INCLUDES[@]}" \
    "$here/cpp_extras.cpp" "${libs[@]}" -o "$tmp/extras-test"
"$tmp/extras-test"
