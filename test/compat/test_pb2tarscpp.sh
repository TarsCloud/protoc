#!/usr/bin/env bash
# Run after building the standalone plugin. Only protobuf and a C++17 compiler are needed.
set -euo pipefail
src=$(cd "$1" && pwd)
plugin=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
cat > paths.cpp <<'CPP'
#include <cassert>
#include "CppPbUtils.h"
int main() {
    assert(ProtoFileBaseName("api/v1/demo-types.proto") == "api/v1/demo-types");
    assert(ProtoFileBaseName("demo.test.protodevel") == "demo.test");
    for (auto name : {"", ".proto", "dir.proto/file", "file", "/demo.proto", "C:/demo.proto",
                      "./demo.proto", "../demo.proto", "a/../demo.proto", "a//demo.proto",
                      "a\\b.proto", "a\"b.proto", "a\nb.proto", "a\rb.proto", "a\tb.proto"}) {
        assert(ProtoFileBaseName(name).empty());
    }
}
CPP
c++ -std=c++17 -I"$src" paths.cpp "$src/CppPbUtils.cpp" -o paths
./paths
mkdir api
echo 'syntax="proto3"; package demo; message Msg {} service Echo { rpc Say(Msg) returns (Msg); }' > api/msg.proto
protoc --plugin=protoc-gen-tars="$plugin" --cpp_out=. --tars_out=. api/msg.proto
grep -Fq '#include "api/msg.pb.h"' api/msg.tars.h
cp api/msg.proto 'api/bad"name.proto'
if protoc --plugin=protoc-gen-tars="$plugin" --tars_out=. 'api/bad"name.proto' 2>invalid.log; then
    echo "accepted an invalid header name" >&2
    exit 1
fi
test ! -e 'api/bad"name.tars.h'
test "$(grep -c 'numeric_limits<int>' api/msg.tars.h)" = 3
# Exercise the actual generated service class with a minimal transport.
sed -n '/class Echo : public tars::Servant/,/end class Echo$/p' api/msg.tars.h > servant.inc
cat > dispatch.cpp <<'CPP'
#include <algorithm>
#include <cassert>
#include <limits>
#include <string>
#include <vector>
#include "api/msg.pb.h"
using namespace std;
namespace tars {
    constexpr int TARSSERVERSUCCESS = 0, TARSSERVERDECODEERR = -1, TARSSERVERENCODEERR = -2, TARSSERVERNOFUNCERR = -3;
    struct Servant {};
    struct Current {
        vector<char> body;
        string getFuncName() const { return "Say"; }
        const vector<char>& getRequestBuffer() const { return body; }
        bool isResponse() const { return true; }
        void sendResponse(int) {}
        void sendResponse(int, vector<char>&) {}
    };
    using TarsCurrentPtr = Current*;
}
namespace demo {
#include "servant.inc"
    struct Handler : Echo {
        int calls = 0;
        Msg Say(const Msg&, tars::TarsCurrentPtr) override { ++calls; return {}; }
    };
}
int main() {
    demo::Handler service;
    tars::Current current;
    vector<char> response;
    assert(service.onDispatch(&current, response) == tars::TARSSERVERSUCCESS);
    assert(service.calls == 1);
    current.body = {8}; // incomplete varint
    assert(service.onDispatch(&current, response) == tars::TARSSERVERDECODEERR);
    assert(service.calls == 1);
}
CPP
flags=$(pkg-config --cflags --libs protobuf)
read -r -a protobuf_flags <<< "$flags"
c++ -std=c++17 -D_GLIBCXX_ASSERTIONS -I. dispatch.cpp api/msg.pb.cc \
    "${protobuf_flags[@]}" -o dispatch
./dispatch
