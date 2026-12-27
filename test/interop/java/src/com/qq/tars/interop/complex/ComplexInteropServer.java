package com.qq.tars.interop.complex;

import com.qq.tars.common.support.Holder;
import com.qq.tars.rpc.protocol.tars.TarsBodyWriter;
import com.qq.tars.server.core.AsyncContext;
import com.qq.tars.interop.complex.interopcommon.CommonMeta;
import com.qq.tars.interop.complex.interopcommon.CommonResult;
import com.qq.tars.interop.complex.interopcommon.CommonStatus;
import com.qq.tars.interop.complex.interopcommon.InteropCommonConst;
import com.qq.tars.interop.complex.interoptest.ComplexServiceServant;
import com.qq.tars.interop.complex.interoptest.InteropTestConst;
import com.qq.tars.interop.complex.interoptest.PushNotice;
import com.qq.tars.support.push.PushHelper;
import com.qq.tars.interop.complex.interoptest.LeafDetail;
import com.qq.tars.interop.complex.interoptest.MiddleRecord;
import com.qq.tars.interop.complex.interoptest.RootEnvelope;
import com.qq.tars.interop.complex.interoptest.StatusCode;
import com.qq.tars.server.core.TarsNativeServer;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CountDownLatch;

/**
 * Standalone zero-reflection TarsJava 2.0 server for the 4x4 cross-language
 * complex RPC interoperability test suite.
 */
public final class ComplexInteropServer {

    public static final String APP_NAME = "InteropTest";
    public static final String SERVER_NAME = "ComplexServer";
    public static final String SERVANT_OBJ = "InteropTest.ComplexServer.ComplexObj";
    public static final String DEFAULT_HOST = "127.0.0.1";
    public static final int DEFAULT_PORT = 19104;

    public static void main(String[] args) throws Exception {
        String host = DEFAULT_HOST;
        int port = DEFAULT_PORT;

        if (args != null && args.length > 0) {
            for (int i = 0; i < args.length; i++) {
                String arg = args[i];
                if (arg == null || arg.isEmpty()) {
                    continue;
                }
                if (arg.startsWith("--host=")) {
                    host = arg.substring("--host=".length()).trim();
                } else if ("--host".equals(arg) && i + 1 < args.length) {
                    host = args[++i].trim();
                } else if (arg.startsWith("--port=")) {
                    port = Integer.parseInt(arg.substring("--port=".length()).trim());
                } else if ("--port".equals(arg) && i + 1 < args.length) {
                    port = Integer.parseInt(args[++i].trim());
                } else if (arg.contains(":")) {
                    int sep = arg.lastIndexOf(':');
                    host = arg.substring(0, sep).trim();
                    port = Integer.parseInt(arg.substring(sep + 1).trim());
                } else if (i == 0 && args.length >= 2 && !args[1].startsWith("--")) {
                    host = arg.trim();
                    port = Integer.parseInt(args[++i].trim());
                } else if (arg.matches("\\d+")) {
                    port = Integer.parseInt(arg.trim());
                } else {
                    host = arg.trim();
                }
            }
        }

        CountDownLatch exitLatch = new CountDownLatch(1);
        ComplexServiceImpl impl = new ComplexServiceImpl();

        try (TarsNativeServer server = TarsNativeServer.builder()
                .app(APP_NAME)
                .server(SERVER_NAME)
                .bind(host, port)
                .shutdownHook(false)
                .servant(SERVANT_OBJ, impl)
                .build()
                .start()) {

            int boundPort = server.getBoundPort();
            Runtime.getRuntime().addShutdownHook(new Thread(() -> {
                server.stop();
                exitLatch.countDown();
            }, "complex-interop-server-shutdown"));

            System.out.println("READY " + host + ":" + boundPort);
            System.out.flush();

            exitLatch.await();
        }
    }

    public static final class ComplexServiceImpl implements ComplexServiceServant {

        @Override
        public int echoScalars(LeafDetail req, Holder<LeafDetail> rsp) {
            LeafDetail src = req != null ? req : new LeafDetail();
            if ("interop-push-probe".equals(src.strVal)) {
                PushNotice notice = new PushNotice();
                notice.seq = src.iVal;
                notice.text = "push";
                PushHelper.pushAsync(PushHelper.currentChannel(), notice.toByteArray());
            }
            if ("interop-oneway-probe".equals(src.strVal)) System.err.println("RPC_ONEWAY_EXECUTED");
            LeafDetail out = copyLeaf(src);
            out.iVal = src.iVal + 1;
            out.uiVal = src.uiVal + 1L;
            out.strVal = "echo:" + nonNull(src.strVal);
            rsp.value = out;
            return src.iVal;
        }

        @Override
        public int handleEnumAndConst(
                int inputStatus,
                int step,
                Holder<Integer> nextStatus,
                Holder<Integer> schemaVersion,
                Holder<String> serviceName) {
            int next;
            if (inputStatus == StatusCode.STATUS_UNKNOWN.value()) {
                next = StatusCode.STATUS_ACTIVE.value();
            } else if (inputStatus == StatusCode.STATUS_ACTIVE.value()) {
                next = StatusCode.STATUS_PENDING.value();
            } else if (inputStatus == StatusCode.STATUS_PENDING.value()) {
                next = StatusCode.STATUS_DEGRADED.value();
            } else if (inputStatus == StatusCode.STATUS_DEGRADED.value()) {
                next = StatusCode.STATUS_FAILED.value();
            } else if (inputStatus == StatusCode.STATUS_FAILED.value()) {
                next = StatusCode.STATUS_ARCHIVED.value();
            } else {
                next = StatusCode.STATUS_UNKNOWN.value();
            }

            nextStatus.value = next;
            schemaVersion.value = InteropTestConst.COMPLEX_SCHEMA_VERSION;
            serviceName.value = InteropTestConst.COMPLEX_SERVICE_NAME;
            if (step == 12345) {
                try {
                    AsyncContext async = AsyncContext.startAsync();
                    java.util.concurrent.CompletableFuture.runAsync(() -> {
                        try {
                            async.writeResult((TarsBodyWriter) os -> {
                                os.write(next, 0);
                                os.write(nextStatus.value, 3);
                                os.write(schemaVersion.value, 4);
                                os.write(serviceName.value, 5);
                            });
                        } catch (java.io.IOException e) {
                            throw new java.io.UncheckedIOException(e);
                        }
                    });
                } catch (java.io.IOException e) {
                    throw new java.io.UncheckedIOException(e);
                }
            }
            return step > 0 ? next : inputStatus;
        }

        @Override
        public int processBinaryAndVectors(
                byte[] rawBytes,
                List<Integer> numbers,
                List<String> texts,
                List<LeafDetail> leaves,
                Holder<byte[]> reversedBytes,
                Holder<List<Integer>> doubledNumbers,
                Holder<List<String>> taggedTexts,
                Holder<List<LeafDetail>> outLeaves) {
            byte[] safeBytes = rawBytes != null ? rawBytes : new byte[0];
            List<Integer> safeNumbers = numbers != null ? numbers : Collections.emptyList();
            List<String> safeTexts = texts != null ? texts : Collections.emptyList();
            List<LeafDetail> safeLeaves = leaves != null ? leaves : Collections.emptyList();

            byte[] rev = new byte[safeBytes.length];
            for (int i = 0; i < safeBytes.length; i++) {
                rev[i] = safeBytes[safeBytes.length - 1 - i];
            }
            reversedBytes.value = rev;

            List<Integer> doubled = new ArrayList<>(safeNumbers.size());
            for (Integer n : safeNumbers) {
                doubled.add((n != null ? n : 0) * 2);
            }
            doubledNumbers.value = doubled;

            List<String> tagged = new ArrayList<>(safeTexts.size());
            for (String s : safeTexts) {
                tagged.add("v:" + nonNull(s));
            }
            taggedTexts.value = tagged;

            List<LeafDetail> copiedLeaves = new ArrayList<>(safeLeaves.size());
            for (LeafDetail leaf : safeLeaves) {
                copiedLeaves.add(copyLeaf(leaf));
            }
            outLeaves.value = copiedLeaves;

            return safeBytes.length + safeNumbers.size() + safeTexts.size() + safeLeaves.size();
        }

        @Override
        public int transformNestedMaps(
                Map<String, String> strMap,
                Map<Integer, List<String>> groupedMap,
                Map<String, LeafDetail> leafMap,
                Holder<Map<String, String>> outStrMap,
                Holder<Map<Integer, List<String>>> outGroupedMap,
                Holder<Map<String, LeafDetail>> outLeafMap) {
            int origSize = (strMap != null ? strMap.size() : 0)
                    + (groupedMap != null ? groupedMap.size() : 0)
                    + (leafMap != null ? leafMap.size() : 0);

            Map<String, String> resStr = new LinkedHashMap<>();
            if (strMap != null) {
                resStr.putAll(strMap);
            }
            resStr.put("server_echo", "ok");
            outStrMap.value = resStr;

            Map<Integer, List<String>> resGrouped = new LinkedHashMap<>();
            if (groupedMap != null) {
                for (Map.Entry<Integer, List<String>> entry : groupedMap.entrySet()) {
                    List<String> vals = entry.getValue();
                    resGrouped.put(entry.getKey(), vals != null ? new ArrayList<>(vals) : new ArrayList<>());
                }
            }
            outGroupedMap.value = resGrouped;

            Map<String, LeafDetail> resLeaf = new LinkedHashMap<>();
            if (leafMap != null) {
                for (Map.Entry<String, LeafDetail> entry : leafMap.entrySet()) {
                    resLeaf.put(entry.getKey(), copyLeaf(entry.getValue()));
                }
            }
            outLeafMap.value = resLeaf;

            return origSize;
        }

        @Override
        public RootEnvelope processDeepStruct(
                RootEnvelope req,
                String serverTag,
                Holder<Integer> totalLeafCount) {
            RootEnvelope src = req != null ? req : new RootEnvelope();
            String tag = nonNull(serverTag);

            int total = countLeaves(src.primaryRecord);
            if (src.historyRecords != null) {
                for (MiddleRecord r : src.historyRecords) {
                    total += countLeaves(r);
                }
            }
            if (src.recordIndex != null) {
                for (MiddleRecord r : src.recordIndex.values()) {
                    total += countLeaves(r);
                }
            }
            totalLeafCount.value = total;

            RootEnvelope rsp = copyRoot(src);
            if (rsp.tags == null) {
                rsp.tags = new ArrayList<>();
            }
            rsp.tags.add(tag);
            rsp.note = nonNull(src.note) + "|" + tag;
            if (rsp.primaryRecord == null) {
                rsp.primaryRecord = new MiddleRecord();
            }
            rsp.primaryRecord.status = StatusCode.STATUS_ACTIVE.value();
            return rsp;
        }

        @Override
        public String computeWithOutParams(
                int baseInt,
                long deltaLong,
                String label,
                Holder<Long> sumOut,
                Holder<List<Integer>> sequenceOut,
                Holder<MiddleRecord> middleOut,
                Holder<RootEnvelope> rootOut) {
            String lbl = nonNull(label);
            long sum = (long) baseInt + deltaLong;
            sumOut.value = sum;
            sequenceOut.value = new ArrayList<>(Arrays.asList(baseInt, baseInt + 1, baseInt + 2));

            LeafDetail computedLeaf = new LeafDetail();
            computedLeaf.flag = true;
            computedLeaf.bVal = (byte) 7;
            computedLeaf.ubVal = (short) 200;
            computedLeaf.sVal = (short) -300;
            computedLeaf.usVal = 40000;
            computedLeaf.iVal = baseInt;
            computedLeaf.uiVal = 3000000100L;
            computedLeaf.lVal = sum;
            computedLeaf.fVal = 1.25F;
            computedLeaf.dVal = 2.5D;
            computedLeaf.strVal = lbl;
            computedLeaf.binaryPayload = new byte[]{0x01, 0x02, 0x7f, (byte) 0x80, (byte) 0xff};
            computedLeaf.optBool = true;
            computedLeaf.optNegInt = -42;
            computedLeaf.optFloat = 2.5F;
            computedLeaf.optStr = "default-leaf";
            computedLeaf.optStatus = StatusCode.STATUS_PENDING.value();

            Map<String, String> metaHeaders = new LinkedHashMap<>();
            metaHeaders.put("src", "compute");
            CommonMeta computedMeta = new CommonMeta();
            computedMeta.traceId = "out-" + lbl;
            computedMeta.sourceLang = "server";
            computedMeta.timestampMs = sum;
            computedMeta.status = CommonStatus.COMMON_CREATED.value();
            computedMeta.priority = 9;
            computedMeta.headers = metaHeaders;

            List<LeafDetail> extraLeaves = new ArrayList<>();
            extraLeaves.add(copyLeaf(computedLeaf));

            Map<String, LeafDetail> namedLeaves = new LinkedHashMap<>();
            namedLeaves.put("primary", copyLeaf(computedLeaf));

            Map<Integer, List<String>> groupedLabels = new LinkedHashMap<>();
            groupedLabels.put(baseInt, new ArrayList<>(Arrays.asList(lbl, "seq")));

            MiddleRecord mid = new MiddleRecord();
            mid.recordId = sum;
            mid.category = lbl;
            mid.status = StatusCode.STATUS_ACTIVE.value();
            mid.commonMeta = copyMeta(computedMeta);
            mid.primaryLeaf = copyLeaf(computedLeaf);
            mid.extraLeaves = extraLeaves;
            mid.namedLeaves = namedLeaves;
            mid.groupedLabels = groupedLabels;
            middleOut.value = mid;

            List<MiddleRecord> history = new ArrayList<>();
            history.add(copyMiddle(mid));

            Map<String, MiddleRecord> index = new LinkedHashMap<>();
            index.put("main", copyMiddle(mid));

            RootEnvelope root = new RootEnvelope();
            root.envelopeId = "root-" + lbl;
            root.schemaVersion = InteropTestConst.COMPLEX_SCHEMA_VERSION;
            root.primaryRecord = copyMiddle(mid);
            root.historyRecords = history;
            root.recordIndex = index;
            root.envelopeMeta = copyMeta(computedMeta);
            root.tags = new ArrayList<>(Arrays.asList(lbl, "computed"));
            root.note = "computed:" + lbl;
            rootOut.value = root;

            return lbl + "=" + sum;
        }

        @Override
        public void voidWithOutOnly(
                String inputKey,
                int repeatCount,
                Holder<String> resultText,
                Holder<byte[]> checksumBytes) {
            String key = nonNull(inputKey);
            if (repeatCount <= 0) {
                resultText.value = "";
            } else {
                StringBuilder sb = new StringBuilder();
                for (int i = 0; i < repeatCount; i++) {
                    if (i > 0) {
                        sb.append('-');
                    }
                    sb.append(key);
                }
                resultText.value = sb.toString();
            }
            checksumBytes.value = new byte[]{
                0x00,
                (byte) (repeatCount & 0x7f),
                0x7f,
                (byte) 0x80,
                (byte) 0xff
            };
        }

        @Override
        public int checkOptionalDefaults(
                LeafDetail probe,
                Holder<Boolean> seenOptBool,
                Holder<Integer> seenOptNegInt,
                Holder<Float> seenOptFloat,
                Holder<String> seenOptStr,
                Holder<Integer> seenOptStatus) {
            LeafDetail p = probe != null ? probe : new LeafDetail();
            seenOptBool.value = p.optBool;
            seenOptNegInt.value = p.optNegInt;
            seenOptFloat.value = p.optFloat;
            seenOptStr.value = nonNull(p.optStr);
            seenOptStatus.value = p.optStatus;
            return p.iVal;
        }

        @Override
        public int routeByKey(
                String routeKey,
                MiddleRecord record,
                Holder<String> echoedRouteKey,
                Holder<MiddleRecord> echoedRecord) {
            String rk = nonNull(routeKey);
            echoedRouteKey.value = rk;
            echoedRecord.value = copyMiddle(record);
            int utf8Len = rk.getBytes(StandardCharsets.UTF_8).length;
            int mod = record != null ? (int) (record.recordId % 1000L) : 0;
            return utf8Len + mod;
        }

        @Override
        public CommonResult batchAggregateCommon(
                List<CommonMeta> batch,
                int targetStatus,
                Holder<CommonMeta> latestMeta,
                Holder<Integer> overallStatus) {
            List<CommonMeta> safeBatch = batch != null ? batch : Collections.emptyList();
            int processedCount = safeBatch.size();
            long totalScore = InteropCommonConst.COMMON_PROTOCOL_VERSION;
            List<String> traceIds = new ArrayList<>(processedCount);
            Map<String, Integer> langCounts = new LinkedHashMap<>();
            CommonMeta latest = null;
            boolean allOk = true;

            for (CommonMeta item : safeBatch) {
                CommonMeta safeItem = item != null ? item : new CommonMeta();
                totalScore += (long) safeItem.priority * 100L;
                traceIds.add(nonNull(safeItem.traceId));
                String lang = nonNull(safeItem.sourceLang);
                langCounts.merge(lang, 1, Integer::sum);
                if (latest == null || safeItem.timestampMs >= latest.timestampMs) {
                    latest = copyMeta(safeItem);
                }
                if (safeItem.status != CommonStatus.COMMON_OK.value()) {
                    allOk = false;
                }
            }

            int status;
            if (processedCount == 0) {
                status = CommonStatus.COMMON_FAILED.value();
                latestMeta.value = new CommonMeta();
            } else {
                status = allOk ? targetStatus : CommonStatus.COMMON_PARTIAL.value();
                latestMeta.value = latest;
            }
            overallStatus.value = status;

            String summary = "count=" + processedCount
                    + ",score=" + totalScore
                    + ",tag=" + InteropCommonConst.COMMON_NAMESPACE_TAG;
            return new CommonResult(status, processedCount, totalScore, summary, traceIds, langCounts);
        }

        private static int countLeaves(MiddleRecord m) {
            if (m == null) {
                return 0;
            }
            int extra = m.extraLeaves != null ? m.extraLeaves.size() : 0;
            int named = m.namedLeaves != null ? m.namedLeaves.size() : 0;
            return 1 + extra + named;
        }

        private static String nonNull(String s) {
            return s != null ? s : "";
        }

        private static LeafDetail copyLeaf(LeafDetail src) {
            if (src == null) {
                return new LeafDetail();
            }
            LeafDetail dst = new LeafDetail();
            dst.flag = src.flag;
            dst.bVal = src.bVal;
            dst.ubVal = src.ubVal;
            dst.sVal = src.sVal;
            dst.usVal = src.usVal;
            dst.iVal = src.iVal;
            dst.uiVal = src.uiVal;
            dst.lVal = src.lVal;
            dst.fVal = src.fVal;
            dst.dVal = src.dVal;
            dst.strVal = nonNull(src.strVal);
            dst.binaryPayload = src.binaryPayload != null ? Arrays.copyOf(src.binaryPayload, src.binaryPayload.length) : null;
            dst.optBool = src.optBool;
            dst.optNegInt = src.optNegInt;
            dst.optFloat = src.optFloat;
            dst.optStr = src.optStr;
            dst.optStatus = src.optStatus;
            return dst;
        }

        private static CommonMeta copyMeta(CommonMeta src) {
            if (src == null) {
                return new CommonMeta();
            }
            CommonMeta dst = new CommonMeta();
            dst.traceId = nonNull(src.traceId);
            dst.sourceLang = nonNull(src.sourceLang);
            dst.timestampMs = src.timestampMs;
            dst.status = src.status;
            dst.priority = src.priority;
            dst.headers = src.headers != null ? new LinkedHashMap<>(src.headers) : null;
            return dst;
        }

        private static MiddleRecord copyMiddle(MiddleRecord src) {
            if (src == null) {
                return new MiddleRecord();
            }
            MiddleRecord dst = new MiddleRecord();
            dst.recordId = src.recordId;
            dst.category = nonNull(src.category);
            dst.status = src.status;
            dst.commonMeta = copyMeta(src.commonMeta);
            dst.primaryLeaf = copyLeaf(src.primaryLeaf);
            if (src.extraLeaves != null) {
                dst.extraLeaves = new ArrayList<>(src.extraLeaves.size());
                for (LeafDetail l : src.extraLeaves) {
                    dst.extraLeaves.add(copyLeaf(l));
                }
            } else {
                dst.extraLeaves = null;
            }
            if (src.namedLeaves != null) {
                dst.namedLeaves = new LinkedHashMap<>();
                for (Map.Entry<String, LeafDetail> e : src.namedLeaves.entrySet()) {
                    dst.namedLeaves.put(e.getKey(), copyLeaf(e.getValue()));
                }
            } else {
                dst.namedLeaves = null;
            }
            if (src.groupedLabels != null) {
                dst.groupedLabels = new LinkedHashMap<>();
                for (Map.Entry<Integer, List<String>> e : src.groupedLabels.entrySet()) {
                    dst.groupedLabels.put(e.getKey(), e.getValue() != null ? new ArrayList<>(e.getValue()) : new ArrayList<>());
                }
            } else {
                dst.groupedLabels = null;
            }
            return dst;
        }

        private static RootEnvelope copyRoot(RootEnvelope src) {
            if (src == null) {
                return new RootEnvelope();
            }
            RootEnvelope dst = new RootEnvelope();
            dst.envelopeId = nonNull(src.envelopeId);
            dst.schemaVersion = src.schemaVersion;
            dst.primaryRecord = copyMiddle(src.primaryRecord);
            if (src.historyRecords != null) {
                dst.historyRecords = new ArrayList<>(src.historyRecords.size());
                for (MiddleRecord r : src.historyRecords) {
                    dst.historyRecords.add(copyMiddle(r));
                }
            } else {
                dst.historyRecords = null;
            }
            if (src.recordIndex != null) {
                dst.recordIndex = new LinkedHashMap<>();
                for (Map.Entry<String, MiddleRecord> e : src.recordIndex.entrySet()) {
                    dst.recordIndex.put(e.getKey(), copyMiddle(e.getValue()));
                }
            } else {
                dst.recordIndex = null;
            }
            dst.envelopeMeta = src.envelopeMeta != null ? copyMeta(src.envelopeMeta) : null;
            dst.tags = src.tags != null ? new ArrayList<>(src.tags) : null;
            dst.note = src.note;
            return dst;
        }
    }
}
