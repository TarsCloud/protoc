#include "complex.h"
#include "servant/Communicator.h"

#include <cmath>
#include <cstdint>
#include <functional>
#include <future>
#include <cstdlib>
#include <iomanip>
#include <iostream>
#include <map>
#include <sstream>
#include <stdexcept>
#include <string>
#include <vector>

using namespace std;
using namespace tars;

namespace
{

static_assert(sizeof(tars::Char) == 1, "tars::Char must be 1 byte");
static_assert(static_cast<int>(static_cast<tars::Char>(-42)) == -42,
              "Must compile with -fsigned-char so tars::Char is signed int8");

std::string bytesToHex(const vector<tars::Char> &v)
{
    std::ostringstream oss;
    oss << "[";
    for (size_t i = 0; i < v.size(); ++i)
    {
        if (i > 0)
        {
            oss << ", ";
        }
        oss << "0x" << std::hex << std::setw(2) << std::setfill('0')
            << static_cast<unsigned int>(static_cast<unsigned char>(v[i]));
    }
    oss << "]";
    return oss.str();
}

template <typename T>
void assertEq(const T &actual, const T &expected, const std::string &ctx)
{
    if (!(actual == expected))
    {
        std::ostringstream oss;
        oss << ctx << ": mismatch (expected=" << expected << ", actual=" << actual << ")";
        throw std::runtime_error(oss.str());
    }
}

void assertCharEq(tars::Char actual, tars::Char expected, const std::string &ctx)
{
    if (actual != expected)
    {
        std::ostringstream oss;
        oss << ctx << ": mismatch (expected=" << static_cast<int>(expected)
            << ", actual=" << static_cast<int>(actual) << ")";
        throw std::runtime_error(oss.str());
    }
}

void assertUInt8Eq(tars::UInt8 actual, tars::UInt8 expected, const std::string &ctx)
{
    if (actual != expected)
    {
        std::ostringstream oss;
        oss << ctx << ": mismatch (expected=" << static_cast<unsigned int>(expected)
            << ", actual=" << static_cast<unsigned int>(actual) << ")";
        throw std::runtime_error(oss.str());
    }
}

void assertBoolEq(tars::Bool actual, tars::Bool expected, const std::string &ctx)
{
    if (actual != expected)
    {
        std::ostringstream oss;
        oss << ctx << ": mismatch (expected=" << (expected ? "true" : "false")
            << ", actual=" << (actual ? "true" : "false") << ")";
        throw std::runtime_error(oss.str());
    }
}

void assertFloatNear(tars::Float actual, tars::Float expected, const std::string &ctx)
{
    if (std::fabs(actual - expected) > 1e-6f)
    {
        std::ostringstream oss;
        oss << ctx << ": float mismatch (expected=" << expected << ", actual=" << actual << ")";
        throw std::runtime_error(oss.str());
    }
}

void assertDoubleNear(tars::Double actual, tars::Double expected, const std::string &ctx)
{
    if (std::fabs(actual - expected) > 1e-9)
    {
        std::ostringstream oss;
        oss << ctx << ": double mismatch (expected=" << expected << ", actual=" << actual << ")";
        throw std::runtime_error(oss.str());
    }
}

void assertStatusCodeEq(InteropTest::StatusCode actual, InteropTest::StatusCode expected, const std::string &ctx)
{
    if (actual != expected)
    {
        std::ostringstream oss;
        oss << ctx << ": StatusCode mismatch (expected=" << static_cast<int>(expected)
            << ", actual=" << static_cast<int>(actual) << ")";
        throw std::runtime_error(oss.str());
    }
}

void assertCommonStatusEq(InteropCommon::CommonStatus actual, InteropCommon::CommonStatus expected, const std::string &ctx)
{
    if (actual != expected)
    {
        std::ostringstream oss;
        oss << ctx << ": CommonStatus mismatch (expected=" << static_cast<int>(expected)
            << ", actual=" << static_cast<int>(actual) << ")";
        throw std::runtime_error(oss.str());
    }
}

void assertBytesEq(const vector<tars::Char> &actual, const vector<tars::Char> &expected, const std::string &ctx)
{
    if (actual != expected)
    {
        std::ostringstream oss;
        oss << ctx << ": bytes mismatch (expected=" << bytesToHex(expected)
            << ", actual=" << bytesToHex(actual) << ")";
        throw std::runtime_error(oss.str());
    }
}

template <typename T>
void assertVecEq(const vector<T> &actual, const vector<T> &expected, const std::string &ctx)
{
    assertEq(actual.size(), expected.size(), ctx + ".size()");
    for (size_t i = 0; i < expected.size(); ++i)
    {
        assertEq(actual[i], expected[i], ctx + "[" + std::to_string(i) + "]");
    }
}

void assertStrMapEq(
    const map<std::string, std::string> &actual,
    const map<std::string, std::string> &expected,
    const std::string &ctx)
{
    assertEq(actual.size(), expected.size(), ctx + ".size()");
    for (const auto &kv : expected)
    {
        auto it = actual.find(kv.first);
        if (it == actual.end())
        {
            throw std::runtime_error(ctx + ": missing key '" + kv.first + "'");
        }
        assertEq(it->second, kv.second, ctx + "[\"" + kv.first + "\"]");
    }
}

void assertStrIntMapEq(
    const map<std::string, tars::Int32> &actual,
    const map<std::string, tars::Int32> &expected,
    const std::string &ctx)
{
    assertEq(actual.size(), expected.size(), ctx + ".size()");
    for (const auto &kv : expected)
    {
        auto it = actual.find(kv.first);
        if (it == actual.end())
        {
            throw std::runtime_error(ctx + ": missing key '" + kv.first + "'");
        }
        assertEq(it->second, kv.second, ctx + "[\"" + kv.first + "\"]");
    }
}

void assertGroupedMapEq(
    const map<tars::Int32, vector<std::string>> &actual,
    const map<tars::Int32, vector<std::string>> &expected,
    const std::string &ctx)
{
    assertEq(actual.size(), expected.size(), ctx + ".size()");
    for (const auto &kv : expected)
    {
        auto it = actual.find(kv.first);
        if (it == actual.end())
        {
            throw std::runtime_error(ctx + ": missing key " + std::to_string(kv.first));
        }
        assertVecEq(it->second, kv.second, ctx + "[" + std::to_string(kv.first) + "]");
    }
}

void assertCommonMetaEq(
    const InteropCommon::CommonMeta &actual,
    const InteropCommon::CommonMeta &expected,
    const std::string &ctx)
{
    assertEq(actual.traceId, expected.traceId, ctx + ".traceId");
    assertEq(actual.sourceLang, expected.sourceLang, ctx + ".sourceLang");
    assertEq(actual.timestampMs, expected.timestampMs, ctx + ".timestampMs");
    assertCommonStatusEq(actual.status, expected.status, ctx + ".status");
    assertEq(actual.priority, expected.priority, ctx + ".priority");
    assertStrMapEq(actual.headers, expected.headers, ctx + ".headers");
}

void assertCommonResultEq(
    const InteropCommon::CommonResult &actual,
    const InteropCommon::CommonResult &expected,
    const std::string &ctx)
{
    assertCommonStatusEq(actual.status, expected.status, ctx + ".status");
    assertEq(actual.processedCount, expected.processedCount, ctx + ".processedCount");
    assertEq(actual.totalScore, expected.totalScore, ctx + ".totalScore");
    assertEq(actual.summary, expected.summary, ctx + ".summary");
    assertVecEq(actual.traceIds, expected.traceIds, ctx + ".traceIds");
    assertStrIntMapEq(actual.langCounts, expected.langCounts, ctx + ".langCounts");
}

void assertLeafDetailEq(
    const InteropTest::LeafDetail &actual,
    const InteropTest::LeafDetail &expected,
    const std::string &ctx)
{
    assertBoolEq(actual.flag, expected.flag, ctx + ".flag");
    assertCharEq(actual.bVal, expected.bVal, ctx + ".bVal");
    assertUInt8Eq(actual.ubVal, expected.ubVal, ctx + ".ubVal");
    assertEq(actual.sVal, expected.sVal, ctx + ".sVal");
    assertEq(actual.usVal, expected.usVal, ctx + ".usVal");
    assertEq(actual.iVal, expected.iVal, ctx + ".iVal");
    assertEq(actual.uiVal, expected.uiVal, ctx + ".uiVal");
    assertEq(actual.lVal, expected.lVal, ctx + ".lVal");
    assertFloatNear(actual.fVal, expected.fVal, ctx + ".fVal");
    assertDoubleNear(actual.dVal, expected.dVal, ctx + ".dVal");
    assertEq(actual.strVal, expected.strVal, ctx + ".strVal");
    assertBytesEq(actual.binaryPayload, expected.binaryPayload, ctx + ".binaryPayload");
    assertBoolEq(actual.optBool, expected.optBool, ctx + ".optBool");
    assertEq(actual.optNegInt, expected.optNegInt, ctx + ".optNegInt");
    assertFloatNear(actual.optFloat, expected.optFloat, ctx + ".optFloat");
    assertEq(actual.optStr, expected.optStr, ctx + ".optStr");
    assertStatusCodeEq(actual.optStatus, expected.optStatus, ctx + ".optStatus");
}

void assertLeafVecEq(
    const vector<InteropTest::LeafDetail> &actual,
    const vector<InteropTest::LeafDetail> &expected,
    const std::string &ctx)
{
    assertEq(actual.size(), expected.size(), ctx + ".size()");
    for (size_t i = 0; i < expected.size(); ++i)
    {
        assertLeafDetailEq(actual[i], expected[i], ctx + "[" + std::to_string(i) + "]");
    }
}

void assertLeafMapEq(
    const map<std::string, InteropTest::LeafDetail> &actual,
    const map<std::string, InteropTest::LeafDetail> &expected,
    const std::string &ctx)
{
    assertEq(actual.size(), expected.size(), ctx + ".size()");
    for (const auto &kv : expected)
    {
        auto it = actual.find(kv.first);
        if (it == actual.end())
        {
            throw std::runtime_error(ctx + ": missing key '" + kv.first + "'");
        }
        assertLeafDetailEq(it->second, kv.second, ctx + "[\"" + kv.first + "\"]");
    }
}

// Explicitly compares EVERY field of MiddleRecord (never relying solely on operator==).
void assertMiddleRecordEq(
    const InteropTest::MiddleRecord &actual,
    const InteropTest::MiddleRecord &expected,
    const std::string &ctx)
{
    assertEq(actual.recordId, expected.recordId, ctx + ".recordId");
    assertEq(actual.category, expected.category, ctx + ".category");
    assertStatusCodeEq(actual.status, expected.status, ctx + ".status");
    assertCommonMetaEq(actual.commonMeta, expected.commonMeta, ctx + ".commonMeta");
    assertLeafDetailEq(actual.primaryLeaf, expected.primaryLeaf, ctx + ".primaryLeaf");
    assertLeafVecEq(actual.extraLeaves, expected.extraLeaves, ctx + ".extraLeaves");
    assertLeafMapEq(actual.namedLeaves, expected.namedLeaves, ctx + ".namedLeaves");
    assertGroupedMapEq(actual.groupedLabels, expected.groupedLabels, ctx + ".groupedLabels");
}

void assertRootEnvelopeEq(
    const InteropTest::RootEnvelope &actual,
    const InteropTest::RootEnvelope &expected,
    const std::string &ctx)
{
    assertEq(actual.envelopeId, expected.envelopeId, ctx + ".envelopeId");
    assertEq(actual.schemaVersion, expected.schemaVersion, ctx + ".schemaVersion");
    assertMiddleRecordEq(actual.primaryRecord, expected.primaryRecord, ctx + ".primaryRecord");
    assertEq(actual.historyRecords.size(), expected.historyRecords.size(), ctx + ".historyRecords.size()");
    for (size_t i = 0; i < expected.historyRecords.size(); ++i)
    {
        assertMiddleRecordEq(
            actual.historyRecords[i],
            expected.historyRecords[i],
            ctx + ".historyRecords[" + std::to_string(i) + "]");
    }
    assertEq(actual.recordIndex.size(), expected.recordIndex.size(), ctx + ".recordIndex.size()");
    for (const auto &kv : expected.recordIndex)
    {
        auto it = actual.recordIndex.find(kv.first);
        if (it == actual.recordIndex.end())
        {
            throw std::runtime_error(ctx + ".recordIndex: missing key '" + kv.first + "'");
        }
        assertMiddleRecordEq(it->second, kv.second, ctx + ".recordIndex[\"" + kv.first + "\"]");
    }
    assertCommonMetaEq(actual.envelopeMeta, expected.envelopeMeta, ctx + ".envelopeMeta");
    assertVecEq(actual.tags, expected.tags, ctx + ".tags");
    assertEq(actual.note, expected.note, ctx + ".note");
}

// Canonical fixtures from test/interop/INTEROP_PLAN.md
InteropTest::LeafDetail makeLeafA()
{
    InteropTest::LeafDetail l;
    l.flag = true;
    l.bVal = -42;
    l.ubVal = 250;
    l.sVal = -12345;
    l.usVal = 60000;
    l.iVal = -987654321;
    l.uiVal = 3000000000u;
    l.lVal = -9000000000123LL;
    l.fVal = 3.25f;
    l.dVal = -123456.625;
    l.strVal = "hello-tars-跨语言-🚀";
    l.binaryPayload = {
        static_cast<tars::Char>(0x00),
        static_cast<tars::Char>(0x01),
        static_cast<tars::Char>(0x7f),
        static_cast<tars::Char>(0x80),
        static_cast<tars::Char>(0xfe),
        static_cast<tars::Char>(0xff)};
    l.optBool = false;
    l.optNegInt = 777;
    l.optFloat = -1.5f;
    l.optStr = "custom-leaf-a";
    l.optStatus = InteropTest::STATUS_DEGRADED;
    return l;
}

InteropTest::LeafDetail makeLeafB()
{
    InteropTest::LeafDetail l;
    l.flag = false;
    l.bVal = 127;
    l.ubVal = 0;
    l.sVal = 32767;
    l.usVal = 1024;
    l.iVal = 42;
    l.uiVal = 4294967290u;
    l.lVal = 9000000000999LL;
    l.fVal = -0.5f;
    l.dVal = 98765.125;
    l.strVal = "leaf-b-中文";
    l.binaryPayload = {
        static_cast<tars::Char>(0xaa),
        static_cast<tars::Char>(0x55),
        static_cast<tars::Char>(0x00)};
    l.optBool = true;
    l.optNegInt = -42;
    l.optFloat = 2.5f;
    l.optStr = "default-leaf";
    l.optStatus = InteropTest::STATUS_PENDING;
    return l;
}

InteropCommon::CommonMeta makeMetaA()
{
    InteropCommon::CommonMeta m;
    m.traceId = "trace-001";
    m.sourceLang = "client";
    m.timestampMs = 1700000001000LL;
    m.status = InteropCommon::COMMON_OK;
    m.priority = 10;
    m.headers = {{"x-env", "interop"}, {"x-empty", ""}};
    return m;
}

InteropCommon::CommonMeta makeMetaB()
{
    InteropCommon::CommonMeta m;
    m.traceId = "trace-002";
    m.sourceLang = "worker";
    m.timestampMs = 1700000002500LL;
    m.status = InteropCommon::COMMON_CREATED;
    m.priority = 20;
    m.headers = {{"x-role", "batch"}};
    return m;
}

InteropTest::LeafDetail makeRequiredOnlyProbe()
{
    InteropTest::LeafDetail probe;
    probe.flag = false;
    probe.bVal = 1;
    probe.ubVal = 2;
    probe.sVal = 3;
    probe.usVal = 4;
    probe.iVal = 303;
    probe.uiVal = 5;
    probe.lVal = 6;
    probe.fVal = 0.5f;
    probe.dVal = 1.25;
    probe.strVal = "req-only";
    return probe;
}

bool parseHostPort(int argc, char *argv[], std::string &host, std::string &port)
{
    if (argc == 1)
    {
        host = "127.0.0.1";
        port = "19101";
        return true;
    }
    if (argc == 2)
    {
        std::string arg = argv[1];
        size_t pos = arg.rfind(':');
        if (pos == std::string::npos || pos == 0 || pos + 1 >= arg.size())
        {
            return false;
        }
        host = arg.substr(0, pos);
        port = arg.substr(pos + 1);
        return true;
    }
    if (argc == 3)
    {
        host = argv[1];
        port = argv[2];
        return !host.empty() && !port.empty();
    }
    return false;
}

} // namespace

int main(int argc, char *argv[])
{
    std::string host;
    std::string port;
    if (!parseHostPort(argc, argv, host, port))
    {
        std::cerr << "Usage: " << argv[0] << " [<host:port> | <host> <port>]" << std::endl;
        return 2;
    }

    const std::string target = host + ":" + port;
    const std::string obj =
        "InteropTest.ComplexServer.ComplexObj@tcp -h " + host + " -p " + port + " -t 10000";

    // Sanity-check generated IDL constants from both common.h and complex.h.
    int passed = 0;
    int failed = 0;

    auto runCase = [&](const std::string &name, const std::function<void()> &fn) {
        try
        {
            fn();
            std::cout << "[PASS] " << name << std::endl;
            ++passed;
        }
        catch (const std::exception &e)
        {
            std::cerr << "[FAIL] " << name << ": " << e.what() << std::endl;
            ++failed;
        }
        catch (...)
        {
            std::cerr << "[FAIL] " << name << ": unknown exception" << std::endl;
            ++failed;
        }
    };

    try
    {
        Communicator comm;
        comm.setProperty("sync-invoke-timeout", "10000");
        comm.setProperty("netthread", "1");

        InteropTest::ComplexServicePrx prx =
            comm.stringToProxy<InteropTest::ComplexServicePrx>(obj);
        prx->tars_set_timeout(10000);

        const InteropTest::LeafDetail leafA = makeLeafA();
        const InteropTest::LeafDetail leafB = makeLeafB();
        const InteropCommon::CommonMeta metaA = makeMetaA();
        const InteropCommon::CommonMeta metaB = makeMetaB();

#ifdef INTEROP_PUSH
        if (getenv("RPC_PUSH") && string(getenv("RPC_PUSH")) == "1") {
            struct Callback : InteropTest::ComplexServicePushCallback<InteropTest::PushNotice> {
                std::promise<string> received;
                void onPush(const InteropTest::PushNotice &notice) override {
                    received.set_value(to_string(notice.seq) + notice.text);
                }
            };
            auto cb = new Callback();
            auto received = cb->received.get_future();
            prx->tars_set_push_callback(ServantProxyCallbackPtr(cb));
            auto probe = leafA;
            probe.iVal = 42;
            probe.strVal = "interop-push-probe";
            InteropTest::LeafDetail out;
            if (prx->echoScalars(probe, out) != probe.iVal ||
                received.wait_for(chrono::seconds(3)) != future_status::ready ||
                received.get() != "42push") throw runtime_error("push missing or invalid");
            cout << "RPC_PUSH_OK" << endl;
        }

#endif
        // 0. tars_ping + generated constants verification
        runCase("0. tars_ping", [&]() {
            assertEq(InteropCommon::COMMON_PROTOCOL_VERSION, static_cast<tars::Int32>(1), "COMMON_PROTOCOL_VERSION");
            assertEq(InteropCommon::COMMON_NAMESPACE_TAG, std::string("interop-common-v1"), "COMMON_NAMESPACE_TAG");
            assertEq(InteropTest::COMPLEX_SCHEMA_VERSION, static_cast<tars::Int32>(3), "COMPLEX_SCHEMA_VERSION");
            assertEq(InteropTest::MAX_BATCH_WEIGHT, static_cast<tars::Int64>(1000000), "MAX_BATCH_WEIGHT");
            assertEq(InteropTest::COMPLEX_SERVICE_NAME, std::string("ComplexInteropService"), "COMPLEX_SERVICE_NAME");
            prx->tars_ping();
        });

        // 1. echoScalars
        runCase("1. echoScalars", [&]() {
            InteropTest::LeafDetail rsp;
            tars::Int32 ret = prx->echoScalars(leafA, rsp);
            assertEq(ret, static_cast<tars::Int32>(-987654321), "echoScalars.ret");

            InteropTest::LeafDetail expected = leafA;
            expected.iVal = -987654320;
            expected.uiVal = 3000000001u;
            expected.strVal = "echo:hello-tars-跨语言-🚀";
            assertLeafDetailEq(rsp, expected, "echoScalars.rsp");
        });

        // 2. handleEnumAndConst (2a and 2b)
        runCase("2. handleEnumAndConst", [&]() {
            // 2a
            InteropTest::StatusCode nextStatus = InteropTest::STATUS_UNKNOWN;
            tars::Int32 schemaVersion = 0;
            std::string serviceName;
            InteropTest::StatusCode ret2a = prx->handleEnumAndConst(
                InteropTest::STATUS_PENDING, 1, nextStatus, schemaVersion, serviceName);
            assertStatusCodeEq(ret2a, InteropTest::STATUS_DEGRADED, "2a.ret");
            assertStatusCodeEq(nextStatus, InteropTest::STATUS_DEGRADED, "2a.nextStatus");
            assertEq(schemaVersion, static_cast<tars::Int32>(3), "2a.schemaVersion");
            assertEq(serviceName, std::string("ComplexInteropService"), "2a.serviceName");

            // 2b
            nextStatus = InteropTest::STATUS_UNKNOWN;
            schemaVersion = 0;
            serviceName.clear();
            InteropTest::StatusCode ret2b = prx->handleEnumAndConst(
                InteropTest::STATUS_FAILED, 0, nextStatus, schemaVersion, serviceName);
            assertStatusCodeEq(ret2b, InteropTest::STATUS_FAILED, "2b.ret");
            assertStatusCodeEq(nextStatus, InteropTest::STATUS_ARCHIVED, "2b.nextStatus");
            assertEq(schemaVersion, static_cast<tars::Int32>(3), "2b.schemaVersion");
            assertEq(serviceName, std::string("ComplexInteropService"), "2b.serviceName");
        });

        // 3. processBinaryAndVectors
        runCase("3. processBinaryAndVectors", [&]() {
            vector<tars::Char> rawBytes = {
                static_cast<tars::Char>(0x00),
                static_cast<tars::Char>(0x11),
                static_cast<tars::Char>(0x7f),
                static_cast<tars::Char>(0x80),
                static_cast<tars::Char>(0xfe),
                static_cast<tars::Char>(0xff)};
            vector<tars::Int32> numbers = {-100, 0, 7, 50000};
            vector<std::string> texts = {"alpha", "", "中文-γ"};
            vector<InteropTest::LeafDetail> leaves = {leafA, leafB};

            vector<tars::Char> reversedBytes;
            vector<tars::Int32> doubledNumbers;
            vector<std::string> taggedTexts;
            vector<InteropTest::LeafDetail> outLeaves;

            tars::Int32 ret = prx->processBinaryAndVectors(
                rawBytes, numbers, texts, leaves,
                reversedBytes, doubledNumbers, taggedTexts, outLeaves);

            assertEq(ret, static_cast<tars::Int32>(15), "processBinaryAndVectors.ret");
            vector<tars::Char> expectedRev = {
                static_cast<tars::Char>(0xff),
                static_cast<tars::Char>(0xfe),
                static_cast<tars::Char>(0x80),
                static_cast<tars::Char>(0x7f),
                static_cast<tars::Char>(0x11),
                static_cast<tars::Char>(0x00)};
            assertBytesEq(reversedBytes, expectedRev, "processBinaryAndVectors.reversedBytes");
            assertVecEq(doubledNumbers, vector<tars::Int32>{-200, 0, 14, 100000},
                        "processBinaryAndVectors.doubledNumbers");
            assertVecEq(taggedTexts, vector<std::string>{"v:alpha", "v:", "v:中文-γ"},
                        "processBinaryAndVectors.taggedTexts");
            assertLeafVecEq(outLeaves, leaves, "processBinaryAndVectors.outLeaves");
        });

        // 4. transformNestedMaps
        runCase("4. transformNestedMaps", [&]() {
            map<std::string, std::string> strMap = {
                {"env", "interop"},
                {"empty", ""},
                {"lang", "4x4"}};
            map<tars::Int32, vector<std::string>> groupedMap = {
                {1, {"a", "b"}},
                {2, {"", "中文"}},
                {99, {"z"}}};
            map<std::string, InteropTest::LeafDetail> leafMap = {
                {"k1", leafA},
                {"k2", leafB}};

            map<std::string, std::string> outStrMap;
            map<tars::Int32, vector<std::string>> outGroupedMap;
            map<std::string, InteropTest::LeafDetail> outLeafMap;

            tars::Int32 ret = prx->transformNestedMaps(
                strMap, groupedMap, leafMap,
                outStrMap, outGroupedMap, outLeafMap);

            assertEq(ret, static_cast<tars::Int32>(8), "transformNestedMaps.ret");
            map<std::string, std::string> expectedStrMap = strMap;
            expectedStrMap["server_echo"] = "ok";
            assertStrMapEq(outStrMap, expectedStrMap, "transformNestedMaps.outStrMap");
            assertGroupedMapEq(outGroupedMap, groupedMap, "transformNestedMaps.outGroupedMap");
            assertLeafMapEq(outLeafMap, leafMap, "transformNestedMaps.outLeafMap");
        });

        // 5. processDeepStruct
        runCase("5. processDeepStruct", [&]() {
            InteropTest::MiddleRecord midPrimary;
            midPrimary.recordId = 1001;
            midPrimary.category = "primary";
            midPrimary.status = InteropTest::STATUS_PENDING;
            midPrimary.commonMeta = metaA;
            midPrimary.primaryLeaf = leafA;
            midPrimary.extraLeaves = {leafB};
            midPrimary.namedLeaves = {{"n1", leafA}, {"n2", leafB}};
            midPrimary.groupedLabels = {{10, {"p1", "p2"}}, {20, {"p3"}}};

            InteropTest::MiddleRecord midHist;
            midHist.recordId = 1002;
            midHist.category = "history";
            midHist.status = InteropTest::STATUS_ARCHIVED;
            midHist.commonMeta = metaB;
            midHist.primaryLeaf = leafB;
            midHist.extraLeaves = {leafA};
            midHist.namedLeaves = {{"h1", leafB}};
            midHist.groupedLabels = {{1, {"hist"}}};

            InteropTest::MiddleRecord midIndexed;
            midIndexed.recordId = 1003;
            midIndexed.category = "index";
            midIndexed.status = InteropTest::STATUS_DEGRADED;
            midIndexed.commonMeta = metaA;
            midIndexed.primaryLeaf = leafA;
            midIndexed.extraLeaves = {};
            midIndexed.namedLeaves = {{"i1", leafB}};
            midIndexed.groupedLabels = {{7, {"idx", "七"}}};

            InteropTest::RootEnvelope req;
            req.envelopeId = "env-deep-01";
            req.schemaVersion = InteropTest::COMPLEX_SCHEMA_VERSION;
            req.primaryRecord = midPrimary;
            req.historyRecords = {midHist};
            req.recordIndex = {{"idx-1", midIndexed}};
            req.envelopeMeta = metaA;
            req.tags = {"init", "v3"};
            req.note = "client-note";

            tars::Int32 totalLeafCount = 0;
            InteropTest::RootEnvelope rsp =
                prx->processDeepStruct(req, "srv-checked", totalLeafCount);

            assertEq(totalLeafCount, static_cast<tars::Int32>(9), "processDeepStruct.totalLeafCount");

            InteropTest::RootEnvelope expected = req;
            expected.tags.push_back("srv-checked");
            expected.note = "client-note|srv-checked";
            expected.primaryRecord.status = InteropTest::STATUS_ACTIVE;
            assertRootEnvelopeEq(rsp, expected, "processDeepStruct.rsp");
        });

        // 6. computeWithOutParams
        runCase("6. computeWithOutParams", [&]() {
            tars::Int64 sumOut = 0;
            vector<tars::Int32> sequenceOut;
            InteropTest::MiddleRecord middleOut;
            InteropTest::RootEnvelope rootOut;

            std::string ret = prx->computeWithOutParams(
                17, 5000000000LL, "calc",
                sumOut, sequenceOut, middleOut, rootOut);

            assertEq(ret, std::string("calc=5000000017"), "computeWithOutParams.ret");
            assertEq(sumOut, static_cast<tars::Int64>(5000000017LL), "computeWithOutParams.sumOut");
            assertVecEq(sequenceOut, vector<tars::Int32>{17, 18, 19}, "computeWithOutParams.sequenceOut");

            InteropTest::LeafDetail expectedLeaf;
            expectedLeaf.flag = true;
            expectedLeaf.bVal = 7;
            expectedLeaf.ubVal = 200;
            expectedLeaf.sVal = -300;
            expectedLeaf.usVal = 40000;
            expectedLeaf.iVal = 17;
            expectedLeaf.uiVal = 3000000100u;
            expectedLeaf.lVal = 5000000017LL;
            expectedLeaf.fVal = 1.25f;
            expectedLeaf.dVal = 2.5;
            expectedLeaf.strVal = "calc";
            expectedLeaf.binaryPayload = {
                static_cast<tars::Char>(0x01),
                static_cast<tars::Char>(0x02),
                static_cast<tars::Char>(0x7f),
                static_cast<tars::Char>(0x80),
                static_cast<tars::Char>(0xff)};
            expectedLeaf.optBool = true;
            expectedLeaf.optNegInt = -42;
            expectedLeaf.optFloat = 2.5f;
            expectedLeaf.optStr = "default-leaf";
            expectedLeaf.optStatus = InteropTest::STATUS_PENDING;

            InteropCommon::CommonMeta expectedMeta;
            expectedMeta.traceId = "out-calc";
            expectedMeta.sourceLang = "server";
            expectedMeta.timestampMs = 5000000017LL;
            expectedMeta.status = InteropCommon::COMMON_CREATED;
            expectedMeta.priority = 9;
            expectedMeta.headers = {{"src", "compute"}};

            InteropTest::MiddleRecord expectedMid;
            expectedMid.recordId = 5000000017LL;
            expectedMid.category = "calc";
            expectedMid.status = InteropTest::STATUS_ACTIVE;
            expectedMid.commonMeta = expectedMeta;
            expectedMid.primaryLeaf = expectedLeaf;
            expectedMid.extraLeaves = {expectedLeaf};
            expectedMid.namedLeaves = {{"primary", expectedLeaf}};
            expectedMid.groupedLabels = {{17, {"calc", "seq"}}};

            InteropTest::RootEnvelope expectedRoot;
            expectedRoot.envelopeId = "root-calc";
            expectedRoot.schemaVersion = InteropTest::COMPLEX_SCHEMA_VERSION;
            expectedRoot.primaryRecord = expectedMid;
            expectedRoot.historyRecords = {expectedMid};
            expectedRoot.recordIndex = {{"main", expectedMid}};
            expectedRoot.envelopeMeta = expectedMeta;
            expectedRoot.tags = {"calc", "computed"};
            expectedRoot.note = "computed:calc";

            assertMiddleRecordEq(middleOut, expectedMid, "computeWithOutParams.middleOut");
            assertRootEnvelopeEq(rootOut, expectedRoot, "computeWithOutParams.rootOut");
        });

        // 7. voidWithOutOnly
        runCase("7. voidWithOutOnly", [&]() {
            std::string resultText;
            vector<tars::Char> checksumBytes;
            prx->voidWithOutOnly("ping", 3, resultText, checksumBytes);

            assertEq(resultText, std::string("ping-ping-ping"), "voidWithOutOnly.resultText");
            vector<tars::Char> expectedChecksum = {
                static_cast<tars::Char>(0x00),
                static_cast<tars::Char>(0x03),
                static_cast<tars::Char>(0x7f),
                static_cast<tars::Char>(0x80),
                static_cast<tars::Char>(0xff)};
            assertBytesEq(checksumBytes, expectedChecksum, "voidWithOutOnly.checksumBytes");
        });

        // 8. checkOptionalDefaults (8a omitted defaults, 8b zero overrides, 8c custom overrides)
        runCase("8. checkOptionalDefaults", [&]() {
            // 8a: omitted / default values
            {
                InteropTest::LeafDetail probe = makeRequiredOnlyProbe();
                tars::Bool seenOptBool = false;
                tars::Int32 seenOptNegInt = 0;
                tars::Float seenOptFloat = 0.0f;
                std::string seenOptStr;
                InteropTest::StatusCode seenOptStatus = InteropTest::STATUS_UNKNOWN;

                tars::Int32 ret = prx->checkOptionalDefaults(
                    probe, seenOptBool, seenOptNegInt, seenOptFloat, seenOptStr, seenOptStatus);
                assertEq(ret, static_cast<tars::Int32>(303), "8a.ret");
                assertBoolEq(seenOptBool, true, "8a.seenOptBool");
                assertEq(seenOptNegInt, static_cast<tars::Int32>(-42), "8a.seenOptNegInt");
                assertFloatNear(seenOptFloat, 2.5f, "8a.seenOptFloat");
                assertEq(seenOptStr, std::string("default-leaf"), "8a.seenOptStr");
                assertStatusCodeEq(seenOptStatus, InteropTest::STATUS_PENDING, "8a.seenOptStatus");
            }

            // 8b: explicit zero / false / empty overrides
            {
                InteropTest::LeafDetail probe = makeRequiredOnlyProbe();
                probe.optBool = false;
                probe.optNegInt = 0;
                probe.optFloat = 0.0f;
                probe.optStr = "";
                probe.optStatus = InteropTest::STATUS_UNKNOWN;

                tars::Bool seenOptBool = true;
                tars::Int32 seenOptNegInt = -42;
                tars::Float seenOptFloat = 2.5f;
                std::string seenOptStr = "stale";
                InteropTest::StatusCode seenOptStatus = InteropTest::STATUS_PENDING;

                tars::Int32 ret = prx->checkOptionalDefaults(
                    probe, seenOptBool, seenOptNegInt, seenOptFloat, seenOptStr, seenOptStatus);
                assertEq(ret, static_cast<tars::Int32>(303), "8b.ret");
                assertBoolEq(seenOptBool, false, "8b.seenOptBool");
                assertEq(seenOptNegInt, static_cast<tars::Int32>(0), "8b.seenOptNegInt");
                assertFloatNear(seenOptFloat, 0.0f, "8b.seenOptFloat");
                assertEq(seenOptStr, std::string(""), "8b.seenOptStr");
                assertStatusCodeEq(seenOptStatus, InteropTest::STATUS_UNKNOWN, "8b.seenOptStatus");
            }

            // 8c: explicit custom non-default overrides
            {
                InteropTest::LeafDetail probe = makeRequiredOnlyProbe();
                probe.optBool = false;
                probe.optNegInt = 999;
                probe.optFloat = -7.25f;
                probe.optStr = "custom-opt";
                probe.optStatus = InteropTest::STATUS_DEGRADED;

                tars::Bool seenOptBool = true;
                tars::Int32 seenOptNegInt = 0;
                tars::Float seenOptFloat = 0.0f;
                std::string seenOptStr;
                InteropTest::StatusCode seenOptStatus = InteropTest::STATUS_UNKNOWN;

                tars::Int32 ret = prx->checkOptionalDefaults(
                    probe, seenOptBool, seenOptNegInt, seenOptFloat, seenOptStr, seenOptStatus);
                assertEq(ret, static_cast<tars::Int32>(303), "8c.ret");
                assertBoolEq(seenOptBool, false, "8c.seenOptBool");
                assertEq(seenOptNegInt, static_cast<tars::Int32>(999), "8c.seenOptNegInt");
                assertFloatNear(seenOptFloat, -7.25f, "8c.seenOptFloat");
                assertEq(seenOptStr, std::string("custom-opt"), "8c.seenOptStr");
                assertStatusCodeEq(seenOptStatus, InteropTest::STATUS_DEGRADED, "8c.seenOptStatus");
            }
        });

        // 9. routeByKey
        runCase("9. routeByKey", [&]() {
            const std::string routeKey = "shard-alpha-01";
            InteropTest::MiddleRecord record;
            record.recordId = 1234567890123LL;
            record.category = "orders";
            record.status = InteropTest::STATUS_ACTIVE;
            record.commonMeta = metaA;
            record.primaryLeaf = leafA;
            record.extraLeaves = {leafB};
            record.namedLeaves = {{"main", leafA}};
            record.groupedLabels = {{5, {"ord-1", "ord-2"}}};

            std::string echoedRouteKey;
            InteropTest::MiddleRecord echoedRecord;
            tars::Int32 ret = prx->routeByKey(routeKey, record, echoedRouteKey, echoedRecord);

            assertEq(ret, static_cast<tars::Int32>(137), "routeByKey.ret");
            assertEq(echoedRouteKey, routeKey, "routeByKey.echoedRouteKey");
            assertMiddleRecordEq(echoedRecord, record, "routeByKey.echoedRecord");
        });

        // 10. batchAggregateCommon (10a all COMMON_OK, 10b mixed -> COMMON_PARTIAL)
        runCase("10. batchAggregateCommon", [&]() {
            // 10a
            {
                InteropCommon::CommonMeta m1;
                m1.traceId = "t-1";
                m1.sourceLang = "cpp";
                m1.timestampMs = 1700000001000LL;
                m1.status = InteropCommon::COMMON_OK;
                m1.priority = 3;
                m1.headers = {{"a", "1"}};

                InteropCommon::CommonMeta m2;
                m2.traceId = "t-2";
                m2.sourceLang = "go";
                m2.timestampMs = 1700000005000LL;
                m2.status = InteropCommon::COMMON_OK;
                m2.priority = 7;
                m2.headers = {{"b", "2"}};

                InteropCommon::CommonMeta m3;
                m3.traceId = "t-3";
                m3.sourceLang = "cpp";
                m3.timestampMs = 1700000003000LL;
                m3.status = InteropCommon::COMMON_OK;
                m3.priority = 5;
                m3.headers = {{"c", "3"}};

                InteropCommon::CommonMeta latestMeta;
                InteropCommon::CommonStatus overallStatus = InteropCommon::COMMON_OK;
                InteropCommon::CommonResult res = prx->batchAggregateCommon(
                    {m1, m2, m3}, InteropCommon::COMMON_CREATED, latestMeta, overallStatus);

                assertCommonStatusEq(overallStatus, InteropCommon::COMMON_CREATED, "10a.overallStatus");
                assertCommonMetaEq(latestMeta, m2, "10a.latestMeta");

                InteropCommon::CommonResult expectedRes;
                expectedRes.status = InteropCommon::COMMON_CREATED;
                expectedRes.processedCount = 3;
                expectedRes.totalScore = 1501;
                expectedRes.summary = "count=3,score=1501,tag=interop-common-v1";
                expectedRes.traceIds = {"t-1", "t-2", "t-3"};
                expectedRes.langCounts = {{"cpp", 2}, {"go", 1}};
                assertCommonResultEq(res, expectedRes, "10a.res");
            }

            // 10b
            {
                InteropCommon::CommonMeta latestMeta;
                InteropCommon::CommonStatus overallStatus = InteropCommon::COMMON_OK;
                InteropCommon::CommonResult res = prx->batchAggregateCommon(
                    {metaA, metaB}, InteropCommon::COMMON_OK, latestMeta, overallStatus);

                assertCommonStatusEq(overallStatus, InteropCommon::COMMON_PARTIAL, "10b.overallStatus");
                assertCommonMetaEq(latestMeta, metaB, "10b.latestMeta");

                InteropCommon::CommonResult expectedRes;
                expectedRes.status = InteropCommon::COMMON_PARTIAL;
                expectedRes.processedCount = 2;
                expectedRes.totalScore = 3001;
                expectedRes.summary = "count=2,score=3001,tag=interop-common-v1";
                expectedRes.traceIds = {"trace-001", "trace-002"};
                expectedRes.langCounts = {{"client", 1}, {"worker", 1}};
                assertCommonResultEq(res, expectedRes, "10b.res");
            }
        });
    }
    catch (const std::exception &e)
    {
        std::cerr << "[FATAL] C++ client error: " << e.what() << std::endl;
        return 1;
    }
    catch (...)
    {
        std::cerr << "[FATAL] C++ client unknown error" << std::endl;
        return 1;
    }

    if (failed > 0 || passed != 11)
    {
        std::cerr << "CPP_CLIENT_FAILED " << target
                  << " (passed=" << passed << ", failed=" << failed << ")" << std::endl;
        return 1;
    }

    std::cout << "CPP_CLIENT_OK " << target << std::endl;
    return 0;
}
