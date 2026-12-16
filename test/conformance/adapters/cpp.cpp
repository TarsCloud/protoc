#include "fields.h"
#include "optional.h"
#include <cstring>
#include <iomanip>
#include <iostream>

using namespace Conformance;

std::string unhex(const std::string &s) {
    std::string bytes;
    for (size_t i = 0; i < s.size(); i += 2)
        bytes.push_back(static_cast<char>(std::stoi(s.substr(i, 2), nullptr, 16)));
    return bytes;
}

template<class T> bool same(const T &a, const T &b) {
    if constexpr (std::is_same_v<T,F32> || std::is_same_v<T,F64>)
        return std::memcmp(&a.data, &b.data, sizeof(a.data)) == 0;
    else
        return a == b;
}

template<class T> int check(const T &want, char **wires) {
    T got;
    if (!*wires) got = want;
    for (; *wires; ++wires) {
        auto bytes = unhex(*wires);
        tars::TarsInputStream<tars::BufferReader> in;
        in.setBuffer(bytes.data(), bytes.size());
        got.readFrom(in);
    }
    if (!same(want, got)) {
        std::cerr << "decoded fields differ from expected value\n";
        return 1;
    }
    tars::TarsOutputStream<tars::BufferWriterVector> out;
    got.writeTo(out);
    std::vector<char> data;
    out.swap(data);
    for (unsigned char b : data)
        std::cout << std::hex << std::setw(2) << std::setfill('0') << unsigned(b);
    return 0;
}

int main(int argc, char **argv) try {
    if (argc < 3) return 2;
    std::string type(argv[1]), v(argv[2]);
    if (type == "OptionalDefaults") {
        if (argc < 5) return 2;
        OptionalDefaults x;
        if (v != "-") x.priority = std::stoi(v);
        if (std::string(argv[3]) != "-") x.count = std::stoi(argv[3]);
        if (std::string(argv[4]) != "-") x.label = unhex(argv[4]);
        return check(x, argv + 5);
    }
    if (type == "F32") {
        F32 x;
        uint32_t bits = std::stoul(v, nullptr, 16);
        std::memcpy(&x.data, &bits, sizeof(bits));
        return check(x, argv + 3);
    }
    if (type == "F64") {
        F64 x;
        uint64_t bits = std::stoull(v, nullptr, 16);
        std::memcpy(&x.data, &bits, sizeof(bits));
        return check(x, argv + 3);
    }
    if (type == "Binary") {
        Binary x;
        auto bytes = unhex(v);
        x.data.assign(bytes.begin(), bytes.end());
        return check(x, argv + 3);
    }
#define FIELD(T, value) if (type == #T) { T x; x.data = value; return check(x, argv + 3); }
    FIELD(I32, std::stoi(v))
    FIELD(Tag14, std::stoi(v))
    FIELD(Tag15, std::stoi(v))
    FIELD(Tag255, std::stoi(v))
    FIELD(I64, std::stoll(v))
    FIELD(U8, std::stoul(v))
    FIELD(U16, std::stoul(v))
    FIELD(U32, std::stoul(v))
    FIELD(Boolean, v == "true")
    FIELD(Text, unhex(v))
    FIELD(Text1, unhex(v))
#undef FIELD
    return 2;
} catch (const std::exception &e) {
    std::cerr << e.what() << '\n';
    return 1;
}
