#include "complex.h"
#include "servant/Application.h"

#include <iostream>
#include <map>
#include <string>
#include <vector>

using namespace std;
using namespace tars;

namespace
{

tars::Int32 countLeaves(const InteropTest::MiddleRecord &m)
{
    return 1 + static_cast<tars::Int32>(m.extraLeaves.size() + m.namedLeaves.size());
}

InteropTest::StatusCode nextStatusInCycle(InteropTest::StatusCode inputStatus)
{
    switch (inputStatus)
    {
        case InteropTest::STATUS_UNKNOWN:
            return InteropTest::STATUS_ACTIVE;
        case InteropTest::STATUS_ACTIVE:
            return InteropTest::STATUS_PENDING;
        case InteropTest::STATUS_PENDING:
            return InteropTest::STATUS_DEGRADED;
        case InteropTest::STATUS_DEGRADED:
            return InteropTest::STATUS_FAILED;
        case InteropTest::STATUS_FAILED:
            return InteropTest::STATUS_ARCHIVED;
        default:
            return InteropTest::STATUS_UNKNOWN;
    }
}

} // namespace

class ComplexServiceImp : public InteropTest::ComplexService
{
public:
    void initialize() override {}
    void destroy() override {}

    // 1. All scalar + unsigned types round-trip & deterministic server transform.
    tars::Int32 echoScalars(
        const InteropTest::LeafDetail &req,
        InteropTest::LeafDetail &rsp,
        tars::TarsCurrentPtr current) override
    {
        if (req.strVal == "interop-push-probe") {
            InteropTest::PushNotice msg;
            msg.seq = req.iVal;
            msg.text = "push";
            tars::TarsOutputStream<tars::BufferWriterVector> os;
            msg.writeTo(os);
            current->sendPushResponse(0, "onNotice", os);
        }
        if (req.strVal == "interop-oneway-probe") std::cerr << "RPC_ONEWAY_EXECUTED" << std::endl;
        rsp = req;
        rsp.iVal = req.iVal + 1;
        rsp.uiVal = req.uiVal + 1;
        rsp.strVal = "echo:" + req.strVal;
        return req.iVal;
    }

    // 2. Enum input, enum return value, enum out param, and const verification.
    InteropTest::StatusCode handleEnumAndConst(
        InteropTest::StatusCode inputStatus,
        tars::Int32 step,
        InteropTest::StatusCode &nextStatus,
        tars::Int32 &schemaVersion,
        std::string &serviceName,
        tars::TarsCurrentPtr /*current*/) override
    {
        nextStatus = nextStatusInCycle(inputStatus);
        schemaVersion = InteropTest::COMPLEX_SCHEMA_VERSION;
        serviceName = InteropTest::COMPLEX_SERVICE_NAME;
        return (step > 0) ? nextStatus : inputStatus;
    }

    // 3. Binary vector<byte> + primitive/string/struct vectors in and out.
    tars::Int32 processBinaryAndVectors(
        const vector<tars::Char> &rawBytes,
        const vector<tars::Int32> &numbers,
        const vector<std::string> &texts,
        const vector<InteropTest::LeafDetail> &leaves,
        vector<tars::Char> &reversedBytes,
        vector<tars::Int32> &doubledNumbers,
        vector<std::string> &taggedTexts,
        vector<InteropTest::LeafDetail> &outLeaves,
        tars::TarsCurrentPtr /*current*/) override
    {
        reversedBytes.assign(rawBytes.rbegin(), rawBytes.rend());

        doubledNumbers.clear();
        doubledNumbers.reserve(numbers.size());
        for (tars::Int32 n : numbers)
        {
            doubledNumbers.push_back(n * 2);
        }

        taggedTexts.clear();
        taggedTexts.reserve(texts.size());
        for (const std::string &s : texts)
        {
            taggedTexts.push_back("v:" + s);
        }

        outLeaves = leaves;

        return static_cast<tars::Int32>(
            rawBytes.size() + numbers.size() + texts.size() + leaves.size());
    }

    // 4. Flat map<string,string>, nested map<int,vector<string>>, and map<string,LeafDetail>.
    tars::Int32 transformNestedMaps(
        const map<std::string, std::string> &strMap,
        const map<tars::Int32, vector<std::string>> &groupedMap,
        const map<std::string, InteropTest::LeafDetail> &leafMap,
        map<std::string, std::string> &outStrMap,
        map<tars::Int32, vector<std::string>> &outGroupedMap,
        map<std::string, InteropTest::LeafDetail> &outLeafMap,
        tars::TarsCurrentPtr /*current*/) override
    {
        outStrMap = strMap;
        outStrMap["server_echo"] = "ok";
        outGroupedMap = groupedMap;
        outLeafMap = leafMap;
        return static_cast<tars::Int32>(
            strMap.size() + groupedMap.size() + leafMap.size());
    }

    // 5. Full 3-level RootEnvelope -> MiddleRecord -> LeafDetail round-trip & mutation.
    InteropTest::RootEnvelope processDeepStruct(
        const InteropTest::RootEnvelope &req,
        const std::string &serverTag,
        tars::Int32 &totalLeafCount,
        tars::TarsCurrentPtr /*current*/) override
    {
        InteropTest::RootEnvelope rsp = req;
        rsp.tags.push_back(serverTag);
        rsp.note = req.note + "|" + serverTag;
        rsp.primaryRecord.status = InteropTest::STATUS_ACTIVE;

        tars::Int32 total = countLeaves(req.primaryRecord);
        for (const auto &r : req.historyRecords)
        {
            total += countLeaves(r);
        }
        for (const auto &kv : req.recordIndex)
        {
            total += countLeaves(kv.second);
        }
        totalLeafCount = total;

        return rsp;
    }

    // 6. Non-void return + primitive out + vector out + Level-2 & Level-3 struct outs.
    std::string computeWithOutParams(
        tars::Int32 baseInt,
        tars::Int64 deltaLong,
        const std::string &label,
        tars::Int64 &sumOut,
        vector<tars::Int32> &sequenceOut,
        InteropTest::MiddleRecord &middleOut,
        InteropTest::RootEnvelope &rootOut,
        tars::TarsCurrentPtr /*current*/) override
    {
        sumOut = static_cast<tars::Int64>(baseInt) + deltaLong;
        sequenceOut = {baseInt, baseInt + 1, baseInt + 2};

        InteropTest::LeafDetail computedLeaf;
        computedLeaf.flag = true;
        computedLeaf.bVal = 7;
        computedLeaf.ubVal = 200;
        computedLeaf.sVal = -300;
        computedLeaf.usVal = 40000;
        computedLeaf.iVal = baseInt;
        computedLeaf.uiVal = 3000000100u;
        computedLeaf.lVal = sumOut;
        computedLeaf.fVal = 1.25f;
        computedLeaf.dVal = 2.5;
        computedLeaf.strVal = label;
        computedLeaf.binaryPayload = {
            static_cast<tars::Char>(0x01),
            static_cast<tars::Char>(0x02),
            static_cast<tars::Char>(0x7f),
            static_cast<tars::Char>(0x80),
            static_cast<tars::Char>(0xff)};
        computedLeaf.optBool = true;
        computedLeaf.optNegInt = -42;
        computedLeaf.optFloat = 2.5f;
        computedLeaf.optStr = "default-leaf";
        computedLeaf.optStatus = InteropTest::STATUS_PENDING;

        InteropCommon::CommonMeta computedMeta;
        computedMeta.traceId = "out-" + label;
        computedMeta.sourceLang = "server";
        computedMeta.timestampMs = sumOut;
        computedMeta.status = InteropCommon::COMMON_CREATED;
        computedMeta.priority = 9;
        computedMeta.headers = {{"src", "compute"}};

        middleOut.resetDefautlt();
        middleOut.recordId = sumOut;
        middleOut.category = label;
        middleOut.status = InteropTest::STATUS_ACTIVE;
        middleOut.commonMeta = computedMeta;
        middleOut.primaryLeaf = computedLeaf;
        middleOut.extraLeaves = {computedLeaf};
        middleOut.namedLeaves = {{"primary", computedLeaf}};
        middleOut.groupedLabels = {{baseInt, {label, "seq"}}};

        rootOut.resetDefautlt();
        rootOut.envelopeId = "root-" + label;
        rootOut.schemaVersion = InteropTest::COMPLEX_SCHEMA_VERSION;
        rootOut.primaryRecord = middleOut;
        rootOut.historyRecords = {middleOut};
        rootOut.recordIndex = {{"main", middleOut}};
        rootOut.envelopeMeta = computedMeta;
        rootOut.tags = {label, "computed"};
        rootOut.note = "computed:" + label;

        return label + "=" + std::to_string(sumOut);
    }

    // 7. Void return type with out parameters only (no tag 0 in response).
    void voidWithOutOnly(
        const std::string &inputKey,
        tars::Int32 repeatCount,
        std::string &resultText,
        vector<tars::Char> &checksumBytes,
        tars::TarsCurrentPtr /*current*/) override
    {
        resultText.clear();
        if (repeatCount > 0)
        {
            for (tars::Int32 i = 0; i < repeatCount; ++i)
            {
                if (i > 0)
                {
                    resultText.push_back('-');
                }
                resultText += inputKey;
            }
        }
        checksumBytes = {
            static_cast<tars::Char>(0x00),
            static_cast<tars::Char>(repeatCount & 0x7f),
            static_cast<tars::Char>(0x7f),
            static_cast<tars::Char>(0x80),
            static_cast<tars::Char>(0xff)};
    }

    // 8. Verify omitted optional defaults vs explicit zero/custom overrides on wire.
    tars::Int32 checkOptionalDefaults(
        const InteropTest::LeafDetail &probe,
        tars::Bool &seenOptBool,
        tars::Int32 &seenOptNegInt,
        tars::Float &seenOptFloat,
        std::string &seenOptStr,
        InteropTest::StatusCode &seenOptStatus,
        tars::TarsCurrentPtr /*current*/) override
    {
        seenOptBool = probe.optBool;
        seenOptNegInt = probe.optNegInt;
        seenOptFloat = probe.optFloat;
        seenOptStr = probe.optStr;
        seenOptStatus = probe.optStatus;
        return probe.iVal;
    }

    // 9. Route-key parameter + key[...] keyed struct (MiddleRecord) verification.
    tars::Int32 routeByKey(
        const std::string &routeKey,
        const InteropTest::MiddleRecord &record,
        std::string &echoedRouteKey,
        InteropTest::MiddleRecord &echoedRecord,
        tars::TarsCurrentPtr /*current*/) override
    {
        echoedRouteKey = routeKey;
        echoedRecord = record;
        return static_cast<tars::Int32>(routeKey.size()) +
               static_cast<tars::Int32>(record.recordId % 1000);
    }

    // 10. Cross-file #include types (CommonMeta, CommonResult, CommonStatus) batch aggregation.
    InteropCommon::CommonResult batchAggregateCommon(
        const vector<InteropCommon::CommonMeta> &batch,
        InteropCommon::CommonStatus targetStatus,
        InteropCommon::CommonMeta &latestMeta,
        InteropCommon::CommonStatus &overallStatus,
        tars::TarsCurrentPtr /*current*/) override
    {
        tars::Int32 processedCount = static_cast<tars::Int32>(batch.size());
        tars::Int64 totalScore = static_cast<tars::Int64>(InteropCommon::COMMON_PROTOCOL_VERSION);
        vector<std::string> traceIds;
        traceIds.reserve(batch.size());
        map<std::string, tars::Int32> langCounts;

        latestMeta.resetDefautlt();
        bool allOk = true;

        for (size_t i = 0; i < batch.size(); ++i)
        {
            const auto &item = batch[i];
            totalScore += static_cast<tars::Int64>(item.priority) * 100;
            traceIds.push_back(item.traceId);
            langCounts[item.sourceLang] += 1;

            if (i == 0 || item.timestampMs >= latestMeta.timestampMs)
            {
                latestMeta = item;
            }
            if (item.status != InteropCommon::COMMON_OK)
            {
                allOk = false;
            }
        }

        if (batch.empty())
        {
            overallStatus = InteropCommon::COMMON_FAILED;
        }
        else if (allOk)
        {
            overallStatus = targetStatus;
        }
        else
        {
            overallStatus = InteropCommon::COMMON_PARTIAL;
        }

        InteropCommon::CommonResult res;
        res.status = overallStatus;
        res.processedCount = processedCount;
        res.totalScore = totalScore;
        res.summary = "count=" + std::to_string(processedCount) +
                      ",score=" + std::to_string(totalScore) +
                      ",tag=" + InteropCommon::COMMON_NAMESPACE_TAG;
        res.traceIds = traceIds;
        res.langCounts = langCounts;
        return res;
    }
};

class ComplexServerApp : public Application
{
public:
    void initialize() override
    {
        addServant<ComplexServiceImp>(
            ServerConfig::Application + "." + ServerConfig::ServerName + ".ComplexObj");
    }

    void destroyApp() override {}
};

ComplexServerApp g_app;

int main(int argc, char *argv[])
{
    try
    {
        g_app.main(argc, argv);
        std::cout << "READY 127.0.0.1:19101" << std::endl;
        g_app.waitForShutdown();
        return 0;
    }
    catch (std::exception &e)
    {
        std::cerr << "std::exception: " << e.what() << std::endl;
    }
    catch (...)
    {
        std::cerr << "unknown exception." << std::endl;
    }
    return 1;
}
