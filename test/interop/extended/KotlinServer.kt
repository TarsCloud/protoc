import com.qq.tars.support.push.PushHelper
import com.qq.tars.common.support.Holder
import com.qq.tars.server.core.TarsNativeServer
import interopcommon.CommonMeta
import interopcommon.CommonResult
import interopcommon.CommonStatus
import interopcommon.InteropCommonConsts
import interoptest.*
import java.util.concurrent.CountDownLatch

private class ComplexService : ComplexServiceServant {
    override fun echoScalars(req: LeafDetail, rsp: Holder<LeafDetail>): Int {
        if (req.strVal == "interop-push-probe") {
            PushHelper.pushAsync(PushHelper.currentChannel(), PushNotice(seq = req.iVal, text = "push").toByteArray())
        }
        if (req.strVal == "interop-oneway-probe") System.err.println("RPC_ONEWAY_EXECUTED")
        rsp.value = req.copy(iVal = req.iVal + 1, uiVal = req.uiVal + 1, strVal = "echo:" + req.strVal)
        return req.iVal
    }

    override fun handleEnumAndConst(
        inputStatus: Int, step: Int, nextStatus: Holder<Int>, schemaVersion: Holder<Int>, serviceName: Holder<String>
    ): Int {
        nextStatus.value = when (inputStatus) {
            StatusCode.STATUS_UNKNOWN.value() -> StatusCode.STATUS_ACTIVE
            StatusCode.STATUS_ACTIVE.value() -> StatusCode.STATUS_PENDING
            StatusCode.STATUS_PENDING.value() -> StatusCode.STATUS_DEGRADED
            StatusCode.STATUS_DEGRADED.value() -> StatusCode.STATUS_FAILED
            StatusCode.STATUS_FAILED.value() -> StatusCode.STATUS_ARCHIVED
            else -> StatusCode.STATUS_UNKNOWN
        }.value()
        schemaVersion.value = InteropTestConsts.COMPLEX_SCHEMA_VERSION
        serviceName.value = InteropTestConsts.COMPLEX_SERVICE_NAME
        return if (step > 0) nextStatus.value else inputStatus
    }

    override fun processBinaryAndVectors(
        rawBytes: ByteArray, numbers: MutableList<Int>, texts: MutableList<String>, leaves: MutableList<LeafDetail>,
        reversedBytes: Holder<ByteArray>, doubledNumbers: Holder<MutableList<Int>>,
        taggedTexts: Holder<MutableList<String>>, outLeaves: Holder<MutableList<LeafDetail>>
    ): Int {
        reversedBytes.value = rawBytes.reversedArray()
        doubledNumbers.value = numbers.mapTo(mutableListOf()) { it * 2 }
        taggedTexts.value = texts.mapTo(mutableListOf()) { "v:$it" }
        outLeaves.value = leaves
        return rawBytes.size + numbers.size + texts.size + leaves.size
    }

    override fun transformNestedMaps(
        strMap: MutableMap<String, String>, groupedMap: MutableMap<Int, MutableList<String>>,
        leafMap: MutableMap<String, LeafDetail>, outStrMap: Holder<MutableMap<String, String>>,
        outGroupedMap: Holder<MutableMap<Int, MutableList<String>>>, outLeafMap: Holder<MutableMap<String, LeafDetail>>
    ): Int {
        outStrMap.value = strMap.toMutableMap().apply { put("server_echo", "ok") }
        outGroupedMap.value = groupedMap
        outLeafMap.value = leafMap
        return strMap.size + groupedMap.size + leafMap.size
    }

    override fun processDeepStruct(req: RootEnvelope, serverTag: String, totalLeafCount: Holder<Int>): RootEnvelope {
        fun count(r: MiddleRecord) = 1 + r.extraLeaves.size + r.namedLeaves.size
        totalLeafCount.value = count(req.primaryRecord) + req.historyRecords.sumOf(::count) +
            req.recordIndex.values.sumOf(::count)
        return req.copy(
            primaryRecord = req.primaryRecord.copy(status = StatusCode.STATUS_ACTIVE.value()),
            tags = req.tags.toMutableList().apply { add(serverTag) },
            note = req.note + "|" + serverTag
        )
    }

    override fun computeWithOutParams(
        baseInt: Int, deltaLong: Long, label: String, sumOut: Holder<Long>, sequenceOut: Holder<MutableList<Int>>,
        middleOut: Holder<MiddleRecord>, rootOut: Holder<RootEnvelope>
    ): String {
        val sum = baseInt + deltaLong
        val leaf = LeafDetail(
            flag = true, bVal = 7, ubVal = 200, sVal = -300, usVal = 40000, iVal = baseInt, uiVal = 3000000100L,
            lVal = sum, fVal = 1.25f, dVal = 2.5, strVal = label, binaryPayload = byteArrayOf(1, 2, 127, -128, -1)
        )
        val meta = CommonMeta(
            traceId = "out-$label", sourceLang = "server", timestampMs = sum,
            status = CommonStatus.COMMON_CREATED.value(), priority = 9, headers = mutableMapOf("src" to "compute")
        )
        val mid = MiddleRecord(
            recordId = sum, category = label, status = StatusCode.STATUS_ACTIVE.value(), commonMeta = meta,
            primaryLeaf = leaf, extraLeaves = mutableListOf(leaf), namedLeaves = mutableMapOf("primary" to leaf),
            groupedLabels = mutableMapOf(baseInt to mutableListOf(label, "seq"))
        )
        sumOut.value = sum
        sequenceOut.value = mutableListOf(baseInt, baseInt + 1, baseInt + 2)
        middleOut.value = mid
        rootOut.value = RootEnvelope(
            envelopeId = "root-$label", schemaVersion = InteropTestConsts.COMPLEX_SCHEMA_VERSION,
            primaryRecord = mid, historyRecords = mutableListOf(mid), recordIndex = mutableMapOf("main" to mid),
            envelopeMeta = meta, tags = mutableListOf(label, "computed"), note = "computed:$label"
        )
        return "$label=$sum"
    }

    override fun voidWithOutOnly(
        inputKey: String, repeatCount: Int, resultText: Holder<String>, checksumBytes: Holder<ByteArray>
    ) {
        resultText.value = (1..repeatCount).joinToString("-") { inputKey }
        checksumBytes.value = byteArrayOf(0, (repeatCount and 127).toByte(), 127, -128, -1)
    }

    override fun checkOptionalDefaults(
        probe: LeafDetail, seenOptBool: Holder<Boolean>, seenOptNegInt: Holder<Int>, seenOptFloat: Holder<Float>,
        seenOptStr: Holder<String>, seenOptStatus: Holder<Int>
    ): Int {
        seenOptBool.value = probe.optBool
        seenOptNegInt.value = probe.optNegInt
        seenOptFloat.value = probe.optFloat
        seenOptStr.value = probe.optStr
        seenOptStatus.value = probe.optStatus
        return probe.iVal
    }

    override fun routeByKey(
        routeKey: String, record: MiddleRecord, echoedRouteKey: Holder<String>, echoedRecord: Holder<MiddleRecord>
    ): Int {
        echoedRouteKey.value = routeKey
        echoedRecord.value = record
        return routeKey.toByteArray().size + (record.recordId % 1000).toInt()
    }

    override fun batchAggregateCommon(
        batch: MutableList<CommonMeta>, targetStatus: Int, latestMeta: Holder<CommonMeta>, overallStatus: Holder<Int>
    ): CommonResult {
        val status = when {
            batch.isEmpty() -> CommonStatus.COMMON_FAILED.value()
            batch.any { it.status != CommonStatus.COMMON_OK.value() } -> CommonStatus.COMMON_PARTIAL.value()
            else -> targetStatus
        }
        val score = InteropCommonConsts.COMMON_PROTOCOL_VERSION + batch.sumOf { it.priority * 100L }
        latestMeta.value = batch.asReversed().maxByOrNull { it.timestampMs } ?: CommonMeta()
        overallStatus.value = status
        return CommonResult(
            status = status, processedCount = batch.size, totalScore = score,
            summary = "count=${batch.size},score=$score,tag=${InteropCommonConsts.COMMON_NAMESPACE_TAG}",
            traceIds = batch.mapTo(mutableListOf()) { it.traceId },
            langCounts = batch.groupingBy { it.sourceLang }.eachCount().toMutableMap()
        )
    }
}

fun main(args: Array<String>) {
    val (host, port) = args
    val server = TarsNativeServer.builder()
        .app("InteropTest").server("ComplexServer").bind(host, port.toInt())
        .shutdownHook(false)
        .servant("InteropTest.ComplexServer.ComplexObj", ComplexService())
        .build().start()
    val stopped = CountDownLatch(1)
    Runtime.getRuntime().addShutdownHook(Thread {
        try {
            server.stop()
        } finally {
            stopped.countDown()
        }
    })
    println("READY $host:${server.boundPort}")
    stopped.await()
}
