package com.qq.tars.interop.complex;

import com.qq.tars.client.Communicator;
import com.qq.tars.client.CommunicatorConfig;
import com.qq.tars.client.CommunicatorFactory;
import com.qq.tars.client.ServantProxy;
import com.qq.tars.common.support.Holder;
import com.qq.tars.interop.complex.interopcommon.CommonMeta;
import com.qq.tars.interop.complex.interopcommon.CommonResult;
import com.qq.tars.interop.complex.interopcommon.CommonStatus;
import com.qq.tars.interop.complex.interopcommon.InteropCommonConst;
import com.qq.tars.interop.complex.interoptest.ComplexServicePrx;
import com.qq.tars.interop.complex.interoptest.InteropTestConst;
import com.qq.tars.interop.complex.interoptest.PushNotice;
import com.qq.tars.protocol.tars.TarsInputStream;
import com.qq.tars.interop.complex.interoptest.LeafDetail;
import com.qq.tars.interop.complex.interoptest.MiddleRecord;
import com.qq.tars.interop.complex.interoptest.RootEnvelope;
import com.qq.tars.interop.complex.interoptest.StatusCode;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;

/**
 * Zero-reflection TarsJava 2.0 client exercising tars_ping and all 10 RPC operations
 * with explicit field-by-field assertions against any compliant 4x4 interop server.
 */
public final class ComplexInteropClient {

    public static final String SERVANT_OBJ = "InteropTest.ComplexServer.ComplexObj";
    public static final String DEFAULT_HOST = "127.0.0.1";
    public static final int DEFAULT_PORT = 19104;
    private static final float FLOAT_TOL = 1e-6F;
    private static final double DOUBLE_TOL = 1e-9D;

    public static void main(String[] args) {
        String host = DEFAULT_HOST;
        int port = DEFAULT_PORT;

        if (args != null && args.length > 0) {
            if (args.length == 1) {
                String arg = args[0].trim();
                if (arg.contains(":")) {
                    int sep = arg.lastIndexOf(':');
                    host = arg.substring(0, sep).trim();
                    port = Integer.parseInt(arg.substring(sep + 1).trim());
                } else if (arg.matches("\\d+")) {
                    port = Integer.parseInt(arg);
                } else {
                    host = arg;
                }
            } else {
                host = args[0].trim();
                port = Integer.parseInt(args[1].trim());
            }
        }

        String hostPort = host + ":" + port;
        String objName = SERVANT_OBJ + "@tcp -h " + host + " -p " + port + " -t 10000";

        CommunicatorConfig cfg = new CommunicatorConfig();
        cfg.setConnectTimeout(10000);
        cfg.setSyncInvokeTimeout(10000);
        Communicator communicator = CommunicatorFactory.getInstance().getCommunicator(cfg);
        ComplexServicePrx proxy = null;
        int passed = 0;
        int failed = 0;

        try {
            proxy = communicator.stringToProxy(ComplexServicePrx.PROXY, objName);

            if ("1".equals(System.getenv("RPC_PUSH"))) {
                java.util.concurrent.BlockingQueue<PushNotice> pushes = new java.util.concurrent.LinkedBlockingQueue<>();
                ((ServantProxy) proxy).setPushCallback(bytes -> {
                    PushNotice notice = new PushNotice();
                    notice.readFrom(new TarsInputStream(bytes));
                    pushes.offer(notice);
                });
                LeafDetail probe = new LeafDetail();
                probe.iVal = 42;
                probe.strVal = "interop-push-probe";
                if (proxy.echoScalars(probe, new Holder<>()) != probe.iVal) throw new AssertionError("probe");
                try {
                    PushNotice notice = pushes.poll(3, java.util.concurrent.TimeUnit.SECONDS);
                    if (notice == null) throw new AssertionError("missing push");
                    if (notice.seq != 42 || !"push".equals(notice.text)) throw new AssertionError("bad push");
                    System.out.println("RPC_PUSH_OK");
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                    throw new AssertionError(e);
                }
            }
            List<NamedCheck> checks = Arrays.asList(
                    new NamedCheck("0. tars_ping", p -> testPing(p)),
                    new NamedCheck("1. echoScalars", p -> testEchoScalars(p)),
                    new NamedCheck("2. handleEnumAndConst", p -> testHandleEnumAndConst(p)),
                    new NamedCheck("3. processBinaryAndVectors", p -> testProcessBinaryAndVectors(p)),
                    new NamedCheck("4. transformNestedMaps", p -> testTransformNestedMaps(p)),
                    new NamedCheck("5. processDeepStruct", p -> testProcessDeepStruct(p)),
                    new NamedCheck("6. computeWithOutParams", p -> testComputeWithOutParams(p)),
                    new NamedCheck("7. voidWithOutOnly", p -> testVoidWithOutOnly(p)),
                    new NamedCheck("8. checkOptionalDefaults", p -> testCheckOptionalDefaults(p)),
                    new NamedCheck("9. routeByKey", p -> testRouteByKey(p)),
                    new NamedCheck("10. batchAggregateCommon", p -> testBatchAggregateCommon(p))
            );

            for (NamedCheck check : checks) {
                try {
                    check.action.run(proxy);
                    System.out.println("[PASS] " + check.name);
                    passed++;
                } catch (Throwable t) {
                    System.err.println("[FAIL] " + check.name + ": " + t.getMessage());
                    t.printStackTrace(System.err);
                    failed++;
                }
            }
        } catch (Throwable t) {
            System.err.println("[FAIL] client setup for " + objName + ": " + t.getMessage());
            t.printStackTrace(System.err);
            failed++;
        } finally {
            if (proxy instanceof ServantProxy) {
                try {
                    ((ServantProxy) proxy).destroy();
                } catch (Throwable ignored) {
                }
            }
            try {
                communicator.shutdown();
            } catch (Throwable ignored) {
            }
        }

        if (failed == 0 && passed == 11) {
            System.out.println("JAVA_CLIENT_OK " + hostPort);
            System.out.flush();
            System.exit(0);
        } else {
            System.err.println("JAVA_CLIENT_FAILED " + hostPort + " (passed=" + passed + ", failed=" + failed + ")");
            System.err.flush();
            System.exit(1);
        }
    }

    @FunctionalInterface
    private interface CheckAction {
        void run(ComplexServicePrx proxy) throws Exception;
    }

    private static final class NamedCheck {
        final String name;
        final CheckAction action;

        NamedCheck(String name, CheckAction action) {
            this.name = name;
            this.action = action;
        }
    }

    // ---------------------------------------------------------------------
    // Canonical Fixtures (INTEROP_PLAN.md Section 3)
    // ---------------------------------------------------------------------

    private static LeafDetail makeLeafA() {
        LeafDetail leaf = new LeafDetail();
        leaf.flag = true;
        leaf.bVal = (byte) -42;
        leaf.ubVal = (short) 250;
        leaf.sVal = (short) -12345;
        leaf.usVal = 60000;
        leaf.iVal = -987654321;
        leaf.uiVal = 3000000000L;
        leaf.lVal = -9000000000123L;
        leaf.fVal = 3.25F;
        leaf.dVal = -123456.625D;
        leaf.strVal = "hello-tars-跨语言-🚀";
        leaf.binaryPayload = new byte[]{0x00, 0x01, 0x7f, (byte) 0x80, (byte) 0xfe, (byte) 0xff};
        leaf.optBool = false;
        leaf.optNegInt = 777;
        leaf.optFloat = -1.5F;
        leaf.optStr = "custom-leaf-a";
        leaf.optStatus = StatusCode.STATUS_DEGRADED.value();
        return leaf;
    }

    private static LeafDetail makeLeafB() {
        LeafDetail leaf = new LeafDetail();
        leaf.flag = false;
        leaf.bVal = (byte) 127;
        leaf.ubVal = (short) 0;
        leaf.sVal = (short) 32767;
        leaf.usVal = 1024;
        leaf.iVal = 42;
        leaf.uiVal = 4294967290L;
        leaf.lVal = 9000000000999L;
        leaf.fVal = -0.5F;
        leaf.dVal = 98765.125D;
        leaf.strVal = "leaf-b-中文";
        leaf.binaryPayload = new byte[]{(byte) 0xaa, 0x55, 0x00};
        leaf.optBool = true;
        leaf.optNegInt = -42;
        leaf.optFloat = 2.5F;
        leaf.optStr = "default-leaf";
        leaf.optStatus = StatusCode.STATUS_PENDING.value();
        return leaf;
    }

    private static CommonMeta makeMetaA() {
        Map<String, String> headers = new LinkedHashMap<>();
        headers.put("x-env", "interop");
        headers.put("x-empty", "");
        return new CommonMeta("trace-001", "client", 1700000001000L, CommonStatus.COMMON_OK.value(), 10, headers);
    }

    private static CommonMeta makeMetaB() {
        Map<String, String> headers = new LinkedHashMap<>();
        headers.put("x-role", "batch");
        return new CommonMeta("trace-002", "worker", 1700000002500L, CommonStatus.COMMON_CREATED.value(), 20, headers);
    }

    private static LeafDetail makeRequiredOnlyProbe() {
        LeafDetail probe = new LeafDetail();
        probe.flag = false;
        probe.bVal = (byte) 1;
        probe.ubVal = (short) 2;
        probe.sVal = (short) 3;
        probe.usVal = 4;
        probe.iVal = 303;
        probe.uiVal = 5L;
        probe.lVal = 6L;
        probe.fVal = 0.5F;
        probe.dVal = 1.25D;
        probe.strVal = "req-only";
        return probe;
    }

    // ---------------------------------------------------------------------
    // Test Scenarios 0..10 (INTEROP_PLAN.md Section 4)
    // ---------------------------------------------------------------------

    private static void testPing(ComplexServicePrx proxy) {
        assertTrue("proxy implements ServantProxy", proxy instanceof ServantProxy);
        ((ServantProxy) proxy).tars_ping();
    }

    private static void testEchoScalars(ComplexServicePrx proxy) {
        LeafDetail req = makeLeafA();
        Holder<LeafDetail> rsp = new Holder<>();
        int ret = proxy.echoScalars(req, rsp);

        assertEquals("echoScalars.ret", -987654321, ret);

        LeafDetail expected = makeLeafA();
        expected.iVal = -987654320;
        expected.uiVal = 3000000001L;
        expected.strVal = "echo:hello-tars-跨语言-🚀";
        assertLeafEquals("echoScalars.rsp", expected, rsp.value);
    }

    private static void testHandleEnumAndConst(ComplexServicePrx proxy) {
        // 2a: step = 1
        Holder<Integer> nextStatusA = new Holder<>();
        Holder<Integer> schemaVersionA = new Holder<>();
        Holder<String> serviceNameA = new Holder<>();
        int retA = proxy.handleEnumAndConst(
                StatusCode.STATUS_PENDING.value(), 1, nextStatusA, schemaVersionA, serviceNameA);
        assertEquals("2a.ret", StatusCode.STATUS_DEGRADED.value(), retA);
        assertEquals("2a.nextStatus", StatusCode.STATUS_DEGRADED.value(), nextStatusA.value);
        assertEquals("2a.schemaVersion", InteropTestConst.COMPLEX_SCHEMA_VERSION, schemaVersionA.value);
        assertEquals("2a.serviceName", InteropTestConst.COMPLEX_SERVICE_NAME, serviceNameA.value);

        // 2b: step = 0
        Holder<Integer> nextStatusB = new Holder<>();
        Holder<Integer> schemaVersionB = new Holder<>();
        Holder<String> serviceNameB = new Holder<>();
        int retB = proxy.handleEnumAndConst(
                StatusCode.STATUS_FAILED.value(), 0, nextStatusB, schemaVersionB, serviceNameB);
        assertEquals("2b.ret", StatusCode.STATUS_FAILED.value(), retB);
        assertEquals("2b.nextStatus", StatusCode.STATUS_ARCHIVED.value(), nextStatusB.value);
        assertEquals("2b.schemaVersion", InteropTestConst.COMPLEX_SCHEMA_VERSION, schemaVersionB.value);
        assertEquals("2b.serviceName", InteropTestConst.COMPLEX_SERVICE_NAME, serviceNameB.value);
    }

    private static void testProcessBinaryAndVectors(ComplexServicePrx proxy) {
        byte[] rawBytes = new byte[]{0x00, 0x11, 0x7f, (byte) 0x80, (byte) 0xfe, (byte) 0xff};
        List<Integer> numbers = Arrays.asList(-100, 0, 7, 50000);
        List<String> texts = Arrays.asList("alpha", "", "中文-γ");
        List<LeafDetail> leaves = Arrays.asList(makeLeafA(), makeLeafB());

        Holder<byte[]> reversedBytes = new Holder<>();
        Holder<List<Integer>> doubledNumbers = new Holder<>();
        Holder<List<String>> taggedTexts = new Holder<>();
        Holder<List<LeafDetail>> outLeaves = new Holder<>();

        int ret = proxy.processBinaryAndVectors(
                rawBytes, numbers, texts, leaves,
                reversedBytes, doubledNumbers, taggedTexts, outLeaves);

        assertEquals("processBinaryAndVectors.ret", 15, ret);
        assertBytesEquals("processBinaryAndVectors.reversedBytes",
                new byte[]{(byte) 0xff, (byte) 0xfe, (byte) 0x80, 0x7f, 0x11, 0x00},
                reversedBytes.value);
        assertEquals("processBinaryAndVectors.doubledNumbers",
                Arrays.asList(-200, 0, 14, 100000),
                doubledNumbers.value);
        assertEquals("processBinaryAndVectors.taggedTexts",
                Arrays.asList("v:alpha", "v:", "v:中文-γ"),
                taggedTexts.value);
        assertLeafListEquals("processBinaryAndVectors.outLeaves", leaves, outLeaves.value);
    }

    private static void testTransformNestedMaps(ComplexServicePrx proxy) {
        Map<String, String> strMap = new LinkedHashMap<>();
        strMap.put("env", "interop");
        strMap.put("empty", "");
        strMap.put("lang", "4x4");

        Map<Integer, List<String>> groupedMap = new LinkedHashMap<>();
        groupedMap.put(1, Arrays.asList("a", "b"));
        groupedMap.put(2, Arrays.asList("", "中文"));
        groupedMap.put(99, Collections.singletonList("z"));

        Map<String, LeafDetail> leafMap = new LinkedHashMap<>();
        leafMap.put("k1", makeLeafA());
        leafMap.put("k2", makeLeafB());

        Holder<Map<String, String>> outStrMap = new Holder<>();
        Holder<Map<Integer, List<String>>> outGroupedMap = new Holder<>();
        Holder<Map<String, LeafDetail>> outLeafMap = new Holder<>();

        int ret = proxy.transformNestedMaps(
                strMap, groupedMap, leafMap, outStrMap, outGroupedMap, outLeafMap);

        assertEquals("transformNestedMaps.ret", 8, ret);

        Map<String, String> expectedStrMap = new LinkedHashMap<>(strMap);
        expectedStrMap.put("server_echo", "ok");
        assertStringMapEquals("transformNestedMaps.outStrMap", expectedStrMap, outStrMap.value);
        assertGroupedMapEquals("transformNestedMaps.outGroupedMap", groupedMap, outGroupedMap.value);
        assertLeafMapEquals("transformNestedMaps.outLeafMap", leafMap, outLeafMap.value);
    }

    private static void testProcessDeepStruct(ComplexServicePrx proxy) {
        MiddleRecord midPrimary = new MiddleRecord();
        midPrimary.recordId = 1001L;
        midPrimary.category = "primary";
        midPrimary.status = StatusCode.STATUS_PENDING.value();
        midPrimary.commonMeta = makeMetaA();
        midPrimary.primaryLeaf = makeLeafA();
        midPrimary.extraLeaves = new ArrayList<>(Collections.singletonList(makeLeafB()));
        Map<String, LeafDetail> primaryNamed = new LinkedHashMap<>();
        primaryNamed.put("n1", makeLeafA());
        primaryNamed.put("n2", makeLeafB());
        midPrimary.namedLeaves = primaryNamed;
        Map<Integer, List<String>> primaryGrouped = new LinkedHashMap<>();
        primaryGrouped.put(10, Arrays.asList("p1", "p2"));
        primaryGrouped.put(20, Collections.singletonList("p3"));
        midPrimary.groupedLabels = primaryGrouped;

        MiddleRecord midHist = new MiddleRecord();
        midHist.recordId = 1002L;
        midHist.category = "history";
        midHist.status = StatusCode.STATUS_ARCHIVED.value();
        midHist.commonMeta = makeMetaB();
        midHist.primaryLeaf = makeLeafB();
        midHist.extraLeaves = new ArrayList<>(Collections.singletonList(makeLeafA()));
        Map<String, LeafDetail> histNamed = new LinkedHashMap<>();
        histNamed.put("h1", makeLeafB());
        midHist.namedLeaves = histNamed;
        Map<Integer, List<String>> histGrouped = new LinkedHashMap<>();
        histGrouped.put(1, Collections.singletonList("hist"));
        midHist.groupedLabels = histGrouped;

        MiddleRecord midIndexed = new MiddleRecord();
        midIndexed.recordId = 1003L;
        midIndexed.category = "index";
        midIndexed.status = StatusCode.STATUS_DEGRADED.value();
        midIndexed.commonMeta = makeMetaA();
        midIndexed.primaryLeaf = makeLeafA();
        midIndexed.extraLeaves = new ArrayList<>();
        Map<String, LeafDetail> indexedNamed = new LinkedHashMap<>();
        indexedNamed.put("i1", makeLeafB());
        midIndexed.namedLeaves = indexedNamed;
        Map<Integer, List<String>> indexedGrouped = new LinkedHashMap<>();
        indexedGrouped.put(7, Arrays.asList("idx", "七"));
        midIndexed.groupedLabels = indexedGrouped;

        RootEnvelope req = new RootEnvelope();
        req.envelopeId = "env-deep-01";
        req.schemaVersion = InteropTestConst.COMPLEX_SCHEMA_VERSION;
        req.primaryRecord = midPrimary;
        req.historyRecords = new ArrayList<>(Collections.singletonList(midHist));
        Map<String, MiddleRecord> recIndex = new LinkedHashMap<>();
        recIndex.put("idx-1", midIndexed);
        req.recordIndex = recIndex;
        req.envelopeMeta = makeMetaA();
        req.tags = new ArrayList<>(Arrays.asList("init", "v3"));
        req.note = "client-note";

        Holder<Integer> totalLeafCount = new Holder<>();
        RootEnvelope rsp = proxy.processDeepStruct(req, "srv-checked", totalLeafCount);

        assertEquals("processDeepStruct.totalLeafCount", 9, totalLeafCount.value);

        // Expected root mirrors req except note, tags, and primaryRecord.status
        req.note = "client-note|srv-checked";
        req.tags = new ArrayList<>(Arrays.asList("init", "v3", "srv-checked"));
        req.primaryRecord.status = StatusCode.STATUS_ACTIVE.value();
        assertRootEquals("processDeepStruct.rsp", req, rsp);
    }

    private static void testComputeWithOutParams(ComplexServicePrx proxy) {
        int baseInt = 17;
        long deltaLong = 5000000000L;
        long expectedSum = 5000000017L;
        String label = "calc";

        Holder<Long> sumOut = new Holder<>();
        Holder<List<Integer>> sequenceOut = new Holder<>();
        Holder<MiddleRecord> middleOut = new Holder<>();
        Holder<RootEnvelope> rootOut = new Holder<>();

        String ret = proxy.computeWithOutParams(
                baseInt, deltaLong, label, sumOut, sequenceOut, middleOut, rootOut);

        assertEquals("computeWithOutParams.ret", "calc=5000000017", ret);
        assertEquals("computeWithOutParams.sumOut", expectedSum, sumOut.value);
        assertEquals("computeWithOutParams.sequenceOut", Arrays.asList(17, 18, 19), sequenceOut.value);

        LeafDetail expectedLeaf = new LeafDetail();
        expectedLeaf.flag = true;
        expectedLeaf.bVal = (byte) 7;
        expectedLeaf.ubVal = (short) 200;
        expectedLeaf.sVal = (short) -300;
        expectedLeaf.usVal = 40000;
        expectedLeaf.iVal = baseInt;
        expectedLeaf.uiVal = 3000000100L;
        expectedLeaf.lVal = expectedSum;
        expectedLeaf.fVal = 1.25F;
        expectedLeaf.dVal = 2.5D;
        expectedLeaf.strVal = label;
        expectedLeaf.binaryPayload = new byte[]{0x01, 0x02, 0x7f, (byte) 0x80, (byte) 0xff};
        expectedLeaf.optBool = true;
        expectedLeaf.optNegInt = -42;
        expectedLeaf.optFloat = 2.5F;
        expectedLeaf.optStr = "default-leaf";
        expectedLeaf.optStatus = StatusCode.STATUS_PENDING.value();

        Map<String, String> expectedMetaHeaders = new LinkedHashMap<>();
        expectedMetaHeaders.put("src", "compute");
        CommonMeta expectedMeta = new CommonMeta(
                "out-" + label, "server", expectedSum, CommonStatus.COMMON_CREATED.value(), 9, expectedMetaHeaders);

        Map<String, LeafDetail> expectedNamed = new LinkedHashMap<>();
        expectedNamed.put("primary", expectedLeaf);
        Map<Integer, List<String>> expectedGrouped = new LinkedHashMap<>();
        expectedGrouped.put(baseInt, Arrays.asList(label, "seq"));

        MiddleRecord expectedMid = new MiddleRecord(
                expectedSum,
                label,
                StatusCode.STATUS_ACTIVE.value(),
                expectedMeta,
                expectedLeaf,
                Collections.singletonList(expectedLeaf),
                expectedNamed,
                expectedGrouped);

        Map<String, MiddleRecord> expectedIndex = new LinkedHashMap<>();
        expectedIndex.put("main", expectedMid);
        RootEnvelope expectedRoot = new RootEnvelope(
                "root-" + label,
                InteropTestConst.COMPLEX_SCHEMA_VERSION,
                expectedMid,
                Collections.singletonList(expectedMid),
                expectedIndex,
                expectedMeta,
                Arrays.asList(label, "computed"),
                "computed:" + label);

        assertMiddleEquals("computeWithOutParams.middleOut", expectedMid, middleOut.value);
        assertRootEquals("computeWithOutParams.rootOut", expectedRoot, rootOut.value);
    }

    private static void testVoidWithOutOnly(ComplexServicePrx proxy) {
        Holder<String> resultText = new Holder<>();
        Holder<byte[]> checksumBytes = new Holder<>();

        proxy.voidWithOutOnly("ping", 3, resultText, checksumBytes);

        assertEquals("voidWithOutOnly.resultText", "ping-ping-ping", resultText.value);
        assertBytesEquals("voidWithOutOnly.checksumBytes",
                new byte[]{0x00, 0x03, 0x7f, (byte) 0x80, (byte) 0xff},
                checksumBytes.value);
    }

    private static void testCheckOptionalDefaults(ComplexServicePrx proxy) {
        // 8a: Omitted / Default values
        LeafDetail probeA = makeRequiredOnlyProbe();
        Holder<Boolean> seenBoolA = new Holder<>();
        Holder<Integer> seenIntA = new Holder<>();
        Holder<Float> seenFloatA = new Holder<>();
        Holder<String> seenStrA = new Holder<>();
        Holder<Integer> seenStatusA = new Holder<>();

        int retA = proxy.checkOptionalDefaults(probeA, seenBoolA, seenIntA, seenFloatA, seenStrA, seenStatusA);
        assertEquals("8a.ret", 303, retA);
        assertEquals("8a.seenOptBool", true, seenBoolA.value);
        assertEquals("8a.seenOptNegInt", -42, seenIntA.value);
        assertFloatEquals("8a.seenOptFloat", 2.5F, seenFloatA.value);
        assertEquals("8a.seenOptStr", "default-leaf", seenStrA.value);
        assertEquals("8a.seenOptStatus", StatusCode.STATUS_PENDING.value(), seenStatusA.value);

        // 8b: Explicit zero/false/empty overrides
        LeafDetail probeB = makeRequiredOnlyProbe();
        probeB.optBool = false;
        probeB.optNegInt = 0;
        probeB.optFloat = 0.0F;
        probeB.optStr = "";
        probeB.optStatus = StatusCode.STATUS_UNKNOWN.value();

        Holder<Boolean> seenBoolB = new Holder<>();
        Holder<Integer> seenIntB = new Holder<>();
        Holder<Float> seenFloatB = new Holder<>();
        Holder<String> seenStrB = new Holder<>();
        Holder<Integer> seenStatusB = new Holder<>();

        int retB = proxy.checkOptionalDefaults(probeB, seenBoolB, seenIntB, seenFloatB, seenStrB, seenStatusB);
        assertEquals("8b.ret", 303, retB);
        assertEquals("8b.seenOptBool", false, seenBoolB.value);
        assertEquals("8b.seenOptNegInt", 0, seenIntB.value);
        assertFloatEquals("8b.seenOptFloat", 0.0F, seenFloatB.value);
        assertEquals("8b.seenOptStr", "", seenStrB.value != null ? seenStrB.value : "");
        assertEquals("8b.seenOptStatus", StatusCode.STATUS_UNKNOWN.value(), seenStatusB.value);

        // 8c: Explicit custom non-default values
        LeafDetail probeC = makeRequiredOnlyProbe();
        probeC.optBool = false;
        probeC.optNegInt = 999;
        probeC.optFloat = -7.25F;
        probeC.optStr = "custom-opt";
        probeC.optStatus = StatusCode.STATUS_DEGRADED.value();

        Holder<Boolean> seenBoolC = new Holder<>();
        Holder<Integer> seenIntC = new Holder<>();
        Holder<Float> seenFloatC = new Holder<>();
        Holder<String> seenStrC = new Holder<>();
        Holder<Integer> seenStatusC = new Holder<>();

        int retC = proxy.checkOptionalDefaults(probeC, seenBoolC, seenIntC, seenFloatC, seenStrC, seenStatusC);
        assertEquals("8c.ret", 303, retC);
        assertEquals("8c.seenOptBool", false, seenBoolC.value);
        assertEquals("8c.seenOptNegInt", 999, seenIntC.value);
        assertFloatEquals("8c.seenOptFloat", -7.25F, seenFloatC.value);
        assertEquals("8c.seenOptStr", "custom-opt", seenStrC.value);
        assertEquals("8c.seenOptStatus", StatusCode.STATUS_DEGRADED.value(), seenStatusC.value);
    }

    private static void testRouteByKey(ComplexServicePrx proxy) {
        String routeKey = "shard-alpha-01";
        Map<String, LeafDetail> named = new LinkedHashMap<>();
        named.put("main", makeLeafA());
        Map<Integer, List<String>> grouped = new LinkedHashMap<>();
        grouped.put(5, Arrays.asList("ord-1", "ord-2"));

        MiddleRecord record = new MiddleRecord(
                1234567890123L,
                "orders",
                StatusCode.STATUS_ACTIVE.value(),
                makeMetaA(),
                makeLeafA(),
                Collections.singletonList(makeLeafB()),
                named,
                grouped);

        Holder<String> echoedRouteKey = new Holder<>();
        Holder<MiddleRecord> echoedRecord = new Holder<>();

        int ret = proxy.routeByKey(routeKey, record, echoedRouteKey, echoedRecord);

        assertEquals("routeByKey.ret", 137, ret);
        assertEquals("routeByKey.echoedRouteKey", routeKey, echoedRouteKey.value);
        // Full field-by-field assertion (NOT relying on keyed equals())
        assertMiddleEquals("routeByKey.echoedRecord", record, echoedRecord.value);

        // Verify key[MiddleRecord, recordId, category] equality & ordering semantics
        MiddleRecord sameKeyDiffStatus = new MiddleRecord();
        sameKeyDiffStatus.recordId = record.recordId;
        sameKeyDiffStatus.category = record.category;
        sameKeyDiffStatus.status = StatusCode.STATUS_ARCHIVED.value();
        assertTrue("routeByKey.keyedCompareToSame", echoedRecord.value.compareTo(sameKeyDiffStatus) == 0);
        assertTrue("routeByKey.keyedEqualsSame", echoedRecord.value.equals(sameKeyDiffStatus));
        assertEquals("routeByKey.keyedHashCodeSame", echoedRecord.value.hashCode(), sameKeyDiffStatus.hashCode());

        MiddleRecord diffKey = new MiddleRecord();
        diffKey.recordId = record.recordId + 1L;
        diffKey.category = record.category;
        diffKey.status = record.status;
        assertTrue("routeByKey.keyedCompareToDiff", echoedRecord.value.compareTo(diffKey) != 0);
        assertTrue("routeByKey.keyedEqualsDiff", !echoedRecord.value.equals(diffKey));
    }

    private static void testBatchAggregateCommon(ComplexServicePrx proxy) {
        // 10a: All COMMON_OK -> targetStatus
        Map<String, String> h1 = new LinkedHashMap<>();
        h1.put("a", "1");
        CommonMeta m1 = new CommonMeta("t-1", "cpp", 1700000001000L, CommonStatus.COMMON_OK.value(), 3, h1);

        Map<String, String> h2 = new LinkedHashMap<>();
        h2.put("b", "2");
        CommonMeta m2 = new CommonMeta("t-2", "go", 1700000005000L, CommonStatus.COMMON_OK.value(), 7, h2);

        Map<String, String> h3 = new LinkedHashMap<>();
        h3.put("c", "3");
        CommonMeta m3 = new CommonMeta("t-3", "cpp", 1700000003000L, CommonStatus.COMMON_OK.value(), 5, h3);

        Holder<CommonMeta> latestA = new Holder<>();
        Holder<Integer> overallA = new Holder<>();
        CommonResult resA = proxy.batchAggregateCommon(
                Arrays.asList(m1, m2, m3), CommonStatus.COMMON_CREATED.value(), latestA, overallA);

        assertEquals("10a.overallStatus", CommonStatus.COMMON_CREATED.value(), overallA.value);
        assertMetaEquals("10a.latestMeta", m2, latestA.value);
        Map<String, Integer> expectedLangA = new LinkedHashMap<>();
        expectedLangA.put("cpp", 2);
        expectedLangA.put("go", 1);
        assertResultEquals("10a.res",
                new CommonResult(
                        CommonStatus.COMMON_CREATED.value(),
                        3,
                        1501L,
                        "count=3,score=1501,tag=" + InteropCommonConst.COMMON_NAMESPACE_TAG,
                        Arrays.asList("t-1", "t-2", "t-3"),
                        expectedLangA),
                resA);

        // 10b: Mixed statuses -> COMMON_PARTIAL
        CommonMeta metaA = makeMetaA();
        CommonMeta metaB = makeMetaB();
        Holder<CommonMeta> latestB = new Holder<>();
        Holder<Integer> overallB = new Holder<>();
        CommonResult resB = proxy.batchAggregateCommon(
                Arrays.asList(metaA, metaB), CommonStatus.COMMON_OK.value(), latestB, overallB);

        assertEquals("10b.overallStatus", CommonStatus.COMMON_PARTIAL.value(), overallB.value);
        assertMetaEquals("10b.latestMeta", metaB, latestB.value);
        Map<String, Integer> expectedLangB = new LinkedHashMap<>();
        expectedLangB.put("client", 1);
        expectedLangB.put("worker", 1);
        assertResultEquals("10b.res",
                new CommonResult(
                        CommonStatus.COMMON_PARTIAL.value(),
                        2,
                        3001L,
                        "count=2,score=3001,tag=" + InteropCommonConst.COMMON_NAMESPACE_TAG,
                        Arrays.asList("trace-001", "trace-002"),
                        expectedLangB),
                resB);
    }

    // ---------------------------------------------------------------------
    // Explicit Field-by-Field Assertion Helpers
    // ---------------------------------------------------------------------

    private static void assertTrue(String label, boolean cond) {
        if (!cond) {
            throw new AssertionError(label + ": expected true");
        }
    }

    private static void assertNotNull(String label, Object actual) {
        if (actual == null) {
            throw new AssertionError(label + ": expected non-null");
        }
    }

    private static void assertEquals(String label, Object expected, Object actual) {
        if (!Objects.equals(expected, actual)) {
            throw new AssertionError(label + ": expected=<" + expected + ">, actual=<" + actual + ">");
        }
    }

    private static void assertFloatEquals(String label, float expected, Float actual) {
        assertNotNull(label, actual);
        if (Math.abs(expected - actual) > FLOAT_TOL) {
            throw new AssertionError(label + ": expected=" + expected + ", actual=" + actual);
        }
    }

    private static void assertDoubleEquals(String label, double expected, double actual) {
        if (Math.abs(expected - actual) > DOUBLE_TOL) {
            throw new AssertionError(label + ": expected=" + expected + ", actual=" + actual);
        }
    }

    private static void assertBytesEquals(String label, byte[] expected, byte[] actual) {
        byte[] exp = expected != null ? expected : new byte[0];
        byte[] act = actual != null ? actual : new byte[0];
        if (!Arrays.equals(exp, act)) {
            throw new AssertionError(label + ": expected=" + Arrays.toString(exp) + ", actual=" + Arrays.toString(act));
        }
    }

    private static void assertLeafEquals(String label, LeafDetail expected, LeafDetail actual) {
        assertNotNull(label, actual);
        assertEquals(label + ".flag", expected.flag, actual.flag);
        assertEquals(label + ".bVal", expected.bVal, actual.bVal);
        assertEquals(label + ".ubVal", expected.ubVal, actual.ubVal);
        assertEquals(label + ".sVal", expected.sVal, actual.sVal);
        assertEquals(label + ".usVal", expected.usVal, actual.usVal);
        assertEquals(label + ".iVal", expected.iVal, actual.iVal);
        assertEquals(label + ".uiVal", expected.uiVal, actual.uiVal);
        assertEquals(label + ".lVal", expected.lVal, actual.lVal);
        assertFloatEquals(label + ".fVal", expected.fVal, actual.fVal);
        assertDoubleEquals(label + ".dVal", expected.dVal, actual.dVal);
        assertEquals(label + ".strVal", expected.strVal, actual.strVal);
        assertBytesEquals(label + ".binaryPayload", expected.binaryPayload, actual.binaryPayload);
        assertEquals(label + ".optBool", expected.optBool, actual.optBool);
        assertEquals(label + ".optNegInt", expected.optNegInt, actual.optNegInt);
        assertFloatEquals(label + ".optFloat", expected.optFloat, actual.optFloat);
        assertEquals(label + ".optStr", expected.optStr, actual.optStr);
        assertEquals(label + ".optStatus", expected.optStatus, actual.optStatus);
    }

    private static void assertMetaEquals(String label, CommonMeta expected, CommonMeta actual) {
        if (expected == null) {
            assertEquals(label, null, actual);
            return;
        }
        assertNotNull(label, actual);
        assertEquals(label + ".traceId", expected.traceId, actual.traceId);
        assertEquals(label + ".sourceLang", expected.sourceLang, actual.sourceLang);
        assertEquals(label + ".timestampMs", expected.timestampMs, actual.timestampMs);
        assertEquals(label + ".status", expected.status, actual.status);
        assertEquals(label + ".priority", expected.priority, actual.priority);
        assertStringMapEquals(label + ".headers", expected.headers, actual.headers);
    }

    private static void assertMiddleEquals(String label, MiddleRecord expected, MiddleRecord actual) {
        assertNotNull(label, actual);
        assertEquals(label + ".recordId", expected.recordId, actual.recordId);
        assertEquals(label + ".category", expected.category, actual.category);
        assertEquals(label + ".status", expected.status, actual.status);
        assertMetaEquals(label + ".commonMeta", expected.commonMeta, actual.commonMeta);
        assertLeafEquals(label + ".primaryLeaf", expected.primaryLeaf, actual.primaryLeaf);
        assertLeafListEquals(label + ".extraLeaves", expected.extraLeaves, actual.extraLeaves);
        assertLeafMapEquals(label + ".namedLeaves", expected.namedLeaves, actual.namedLeaves);
        assertGroupedMapEquals(label + ".groupedLabels", expected.groupedLabels, actual.groupedLabels);
    }

    private static void assertRootEquals(String label, RootEnvelope expected, RootEnvelope actual) {
        assertNotNull(label, actual);
        assertEquals(label + ".envelopeId", expected.envelopeId, actual.envelopeId);
        assertEquals(label + ".schemaVersion", expected.schemaVersion, actual.schemaVersion);
        assertMiddleEquals(label + ".primaryRecord", expected.primaryRecord, actual.primaryRecord);

        List<MiddleRecord> expHist = expected.historyRecords != null ? expected.historyRecords : Collections.emptyList();
        List<MiddleRecord> actHist = actual.historyRecords != null ? actual.historyRecords : Collections.emptyList();
        assertEquals(label + ".historyRecords.size", expHist.size(), actHist.size());
        for (int i = 0; i < expHist.size(); i++) {
            assertMiddleEquals(label + ".historyRecords[" + i + "]", expHist.get(i), actHist.get(i));
        }

        Map<String, MiddleRecord> expIdx = expected.recordIndex != null ? expected.recordIndex : Collections.emptyMap();
        Map<String, MiddleRecord> actIdx = actual.recordIndex != null ? actual.recordIndex : Collections.emptyMap();
        assertEquals(label + ".recordIndex.size", expIdx.size(), actIdx.size());
        for (Map.Entry<String, MiddleRecord> e : expIdx.entrySet()) {
            assertTrue(label + ".recordIndex missing key " + e.getKey(), actIdx.containsKey(e.getKey()));
            assertMiddleEquals(label + ".recordIndex[" + e.getKey() + "]", e.getValue(), actIdx.get(e.getKey()));
        }

        assertMetaEquals(label + ".envelopeMeta", expected.envelopeMeta, actual.envelopeMeta);

        List<String> expTags = expected.tags != null ? expected.tags : Collections.emptyList();
        List<String> actTags = actual.tags != null ? actual.tags : Collections.emptyList();
        assertEquals(label + ".tags", expTags, actTags);
        assertEquals(label + ".note", expected.note, actual.note);
    }

    private static void assertResultEquals(String label, CommonResult expected, CommonResult actual) {
        assertNotNull(label, actual);
        assertEquals(label + ".status", expected.status, actual.status);
        assertEquals(label + ".processedCount", expected.processedCount, actual.processedCount);
        assertEquals(label + ".totalScore", expected.totalScore, actual.totalScore);
        assertEquals(label + ".summary", expected.summary, actual.summary);
        List<String> expTraces = expected.traceIds != null ? expected.traceIds : Collections.emptyList();
        List<String> actTraces = actual.traceIds != null ? actual.traceIds : Collections.emptyList();
        assertEquals(label + ".traceIds", expTraces, actTraces);
        Map<String, Integer> expCounts = expected.langCounts != null ? expected.langCounts : Collections.emptyMap();
        Map<String, Integer> actCounts = actual.langCounts != null ? actual.langCounts : Collections.emptyMap();
        assertEquals(label + ".langCounts", expCounts, actCounts);
    }

    private static void assertLeafListEquals(String label, List<LeafDetail> expected, List<LeafDetail> actual) {
        List<LeafDetail> exp = expected != null ? expected : Collections.emptyList();
        List<LeafDetail> act = actual != null ? actual : Collections.emptyList();
        assertEquals(label + ".size", exp.size(), act.size());
        for (int i = 0; i < exp.size(); i++) {
            assertLeafEquals(label + "[" + i + "]", exp.get(i), act.get(i));
        }
    }

    private static void assertLeafMapEquals(String label, Map<String, LeafDetail> expected, Map<String, LeafDetail> actual) {
        Map<String, LeafDetail> exp = expected != null ? expected : Collections.emptyMap();
        Map<String, LeafDetail> act = actual != null ? actual : Collections.emptyMap();
        assertEquals(label + ".size", exp.size(), act.size());
        for (Map.Entry<String, LeafDetail> e : exp.entrySet()) {
            assertTrue(label + " missing key " + e.getKey(), act.containsKey(e.getKey()));
            assertLeafEquals(label + "[" + e.getKey() + "]", e.getValue(), act.get(e.getKey()));
        }
    }

    private static void assertStringMapEquals(String label, Map<String, String> expected, Map<String, String> actual) {
        Map<String, String> exp = expected != null ? expected : Collections.emptyMap();
        Map<String, String> act = actual != null ? actual : Collections.emptyMap();
        assertEquals(label + ".size", exp.size(), act.size());
        for (Map.Entry<String, String> e : exp.entrySet()) {
            assertTrue(label + " missing key " + e.getKey(), act.containsKey(e.getKey()));
            assertEquals(label + "[" + e.getKey() + "]", e.getValue(), act.get(e.getKey()));
        }
    }

    private static void assertGroupedMapEquals(
            String label,
            Map<Integer, List<String>> expected,
            Map<Integer, List<String>> actual) {
        Map<Integer, List<String>> exp = expected != null ? expected : Collections.emptyMap();
        Map<Integer, List<String>> act = actual != null ? actual : Collections.emptyMap();
        assertEquals(label + ".size", exp.size(), act.size());
        for (Map.Entry<Integer, List<String>> e : exp.entrySet()) {
            assertTrue(label + " missing key " + e.getKey(), act.containsKey(e.getKey()));
            List<String> expList = e.getValue() != null ? e.getValue() : Collections.emptyList();
            List<String> actList = act.get(e.getKey()) != null ? act.get(e.getKey()) : Collections.emptyList();
            assertEquals(label + "[" + e.getKey() + "]", expList, actList);
        }
    }
}
