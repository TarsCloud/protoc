import com.qq.tars.client.CommunicatorConfig
import com.qq.tars.client.CommunicatorFactory
import com.qq.tars.client.ServantProxy
import com.qq.tars.common.support.Holder
import interopcommon.CommonMeta
import interoptest.*

private fun exercise(p: ComplexServicePrx) {
    (p as ServantProxy).tars_ping()
    if (System.getenv("RPC_PUSH") == "1") {
        val pushes = java.util.concurrent.LinkedBlockingQueue<PushNotice>()
        p.setPushCallback(com.qq.tars.client.push.PushCallback.typed({ PushNotice() }, { pushes.offer(it) }))
        check(p.echoScalars(LeafDetail(iVal = 42, strVal = "interop-push-probe"), Holder()) == 42)
        val notice = checkNotNull(pushes.poll(3, java.util.concurrent.TimeUnit.SECONDS))
        check(notice.seq == 42 && notice.text == "push")
        println("RPC_PUSH_OK")
    }
    val raw = byteArrayOf(0, -128, -1)
    val leaf = LeafDetail(iVal = 42, uiVal = 3000000000L, lVal = 9000000000999L,
        strVal = "中文", binaryPayload = raw)
    val echo = Holder<LeafDetail>()
    check(p.echoScalars(leaf, echo) == 42)
    check(echo.value.run { iVal == 43 && uiVal == 3000000001L && lVal == leaf.lVal &&
        strVal == "echo:中文" && binaryPayload.contentEquals(raw) })
    val next = Holder<Int>()
    val version = Holder<Int>()
    val name = Holder<String>()
    for (step in 0..1) {
        check((p as ComplexServicePrxProxy).handleEnumAndConst(
            inputStatus = 2, step = step, nextStatus = next, schemaVersion = version, serviceName = name, ctx = null) == if (step == 0) 2 else 10)
        check(next.value == 10 && version.value == 3 && name.value == "ComplexInteropService")
    }
    val bytes = Holder<ByteArray>()
    val nums = Holder<MutableList<Int>>()
    val words = Holder<MutableList<String>>()
    val items = Holder<MutableList<LeafDetail>>()
    check(p.processBinaryAndVectors(raw, mutableListOf(-2, 3), mutableListOf("a", "中"),
        mutableListOf(leaf), bytes, nums, words, items) == 8)
    check(bytes.value.contentEquals(raw.reversedArray()) && nums.value == listOf(-4, 6))
    check(words.value == listOf("v:a", "v:中") && items.value.single().strVal == "中文")
    val groups = mutableMapOf(5 to mutableListOf("x", "y"))
    val labels = Holder<MutableMap<String, String>>()
    val grouped = Holder<MutableMap<Int, MutableList<String>>>()
    val named = Holder<MutableMap<String, LeafDetail>>()
    check(p.transformNestedMaps(mutableMapOf("a" to "b"), groups, mutableMapOf("k" to leaf),
        labels, grouped, named) == 3)
    check(labels.value == mapOf("a" to "b", "server_echo" to "ok") && grouped.value == groups)
    check(named.value.getValue("k").uiVal == 3000000000L)
    val meta = CommonMeta("T", "kt", 5000000000L)
    val mid = MiddleRecord(1234, "c", 10, meta, leaf, groupedLabels = groups)
    val root = RootEnvelope("R", 3, mid, mutableListOf(mid), mutableMapOf("m" to mid), meta, mutableListOf("x"))
    val count = Holder<Int>()
    val result = p.processDeepStruct(root, "tag", count)
    check(count.value == 3 && result.tags == listOf("x", "tag") && result.note == "root-default|tag")
    check(result.primaryRecord.status == 1 && result.recordIndex.getValue("m").status == 10)
    val total = Holder<Long>()
    val record = Holder<MiddleRecord>()
    val envelope = Holder<RootEnvelope>()
    check(p.computeWithOutParams(5, 5000000000L, "sum", total, nums, record, envelope) == "sum=5000000005")
    check(total.value == 5000000005L && nums.value == listOf(5, 6, 7) && record.value.recordId == total.value)
    check(envelope.value.primaryRecord.groupedLabels[5] == listOf("sum", "seq"))
    val text = Holder<String>()
    p.voidWithOutOnly("中文", 3, text, bytes)
    check(text.value == "中文-中文-中文" && bytes.value.contentEquals(byteArrayOf(0, 3, 127, -128, -1)))
    val flag = Holder<Boolean>()
    val num = Holder<Int>()
    val scalar = Holder<Float>()
    val status = Holder<Int>()
    check(leaf.optBool && leaf.optNegInt == -42 && leaf.optFloat == 2.5f &&
        leaf.optStr == "default-leaf" && leaf.optStatus == 2)
    for (v in listOf(leaf, leaf.copy(optBool=false, optNegInt=0, optFloat=0f, optStr="", optStatus=0),
        leaf.copy(optBool=false, optNegInt=999, optFloat=-7.25f, optStr="custom-opt", optStatus=11))) {
        check(p.checkOptionalDefaults(v, flag, num, scalar, text, status) == 42)
        check(flag.value == v.optBool && num.value == v.optNegInt && scalar.value == v.optFloat &&
            text.value == v.optStr && status.value == v.optStatus)
    }
    check(p.routeByKey("key", mid, text, record) == 237)
    check(text.value == "key" && record.value.recordId == 1234L && record.value.primaryLeaf.strVal == "中文")
    val latest = Holder<CommonMeta>()
    for ((input, expected) in listOf(0 to 1, 11 to 10)) {
        val batch = mutableListOf(meta, CommonMeta("U", "kt", 99, input))
        val summary = p.batchAggregateCommon(batch, 1, latest, status)
        check(status.value == expected && summary.status == expected && latest.value.traceId == "T")
        check(summary.totalScore == 1001L && summary.traceIds == listOf("T", "U") && summary.langCounts["kt"] == 2)
    }
}

fun main(args: Array<String>) {
    val (host, port) = args
    val communicator = CommunicatorFactory.getInstance().getCommunicator(CommunicatorConfig())
    try {
        val p = communicator.stringToProxy(ComplexServicePrx.PROXY,
            "InteropTest.ComplexServer.ComplexObj@tcp -h $host -p $port -t 10000")
        try {
            exercise(p)
        } finally {
            (p as ServantProxy).destroy()
        }
    } finally {
        communicator.shutdown()
    }
    println("KOTLIN_CLIENT_OK $host:$port")
}
