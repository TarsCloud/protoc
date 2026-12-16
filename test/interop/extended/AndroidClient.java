import com.qq.tars.android.TarsClient;
import com.qq.tars.common.support.Holder;
import prx.InteropCommon.CommonMeta;
import prx.InteropCommon.CommonResult;
import prx.InteropTest.ComplexServicePrx;
import prx.InteropTest.PushNotice;
import com.qq.tars.client.push.PushCallback;
import prx.InteropTest.LeafDetail;
import prx.InteropTest.MiddleRecord;
import prx.InteropTest.RootEnvelope;

import java.util.Arrays;
import java.util.Collections;
import java.util.Map;

public final class AndroidClient {
    private static void check(boolean ok, String method) {
        if (!ok) throw new AssertionError(method);
    }

    private static void exercise(ComplexServicePrx p) {
        byte[] raw = {0, -128, -1};
        LeafDetail leaf = new LeafDetail();
        leaf.iVal = 42;
        leaf.uiVal = 3000000000L;
        leaf.lVal = 9000000000999L;
        leaf.strVal = "中文";
        leaf.binaryPayload = raw;
        Holder<LeafDetail> echo = new Holder<>();
        check(p.echoScalars(leaf, echo) == 42 && echo.value.iVal == 43 && echo.value.uiVal == 3000000001L
                && echo.value.lVal == leaf.lVal && "echo:中文".equals(echo.value.strVal)
                && Arrays.equals(raw, echo.value.binaryPayload), "echoScalars");

        Holder<Integer> next = new Holder<>(), version = new Holder<>();
        Holder<String> text = new Holder<>();
        for (int step = 0; step <= 1; step++) {
            check(p.handleEnumAndConst(2, step, next, version, text) == (step == 0 ? 2 : 10)
                    && next.value == 10 && version.value == 3 && "ComplexInteropService".equals(text.value),
                    "handleEnumAndConst");
        }

        Holder<byte[]> data = new Holder<>();
        Holder<int[]> nums = new Holder<>();
        Holder<String[]> words = new Holder<>();
        Holder<LeafDetail[]> items = new Holder<>();
        check(p.processBinaryAndVectors(raw, new int[]{-2, 3}, new String[]{"a", "中"},
                new LeafDetail[]{leaf}, data, nums, words, items) == 8
                && Arrays.equals(data.value, new byte[]{-1, -128, 0})
                && Arrays.equals(nums.value, new int[]{-4, 6})
                && Arrays.equals(words.value, new String[]{"v:a", "v:中"})
                && "中文".equals(items.value[0].strVal), "processBinaryAndVectors");

        Map<Integer, String[]> groups = Collections.singletonMap(5, new String[]{"x", "y"});
        Holder<Map<String, String>> labels = new Holder<>();
        Holder<Map<Integer, String[]>> grouped = new Holder<>();
        Holder<Map<String, LeafDetail>> named = new Holder<>();
        check(p.transformNestedMaps(Collections.singletonMap("a", "b"), groups,
                Collections.singletonMap("k", leaf), labels, grouped, named) == 3
                && "b".equals(labels.value.get("a")) && "ok".equals(labels.value.get("server_echo"))
                && Arrays.equals(grouped.value.get(5), groups.get(5))
                && named.value.get("k").uiVal == 3000000000L, "transformNestedMaps");

        CommonMeta meta = new CommonMeta();
        meta.traceId = "T";
        meta.sourceLang = "android";
        meta.timestampMs = 5000000000L;
        MiddleRecord mid = new MiddleRecord();
        mid.recordId = 1234;
        mid.category = "c";
        mid.status = 10;
        mid.primaryLeaf = leaf;
        mid.commonMeta = meta;
        mid.groupedLabels = groups;
        RootEnvelope root = new RootEnvelope();
        root.envelopeId = "R";
        root.schemaVersion = 3;
        root.primaryRecord = mid;
        root.historyRecords = new MiddleRecord[]{mid};
        root.recordIndex = Collections.singletonMap("m", mid);
        root.envelopeMeta = meta;
        root.tags = new String[]{"x"};
        Holder<Integer> count = new Holder<>();
        RootEnvelope result = p.processDeepStruct(root, "tag", count);
        check(count.value == 3 && Arrays.equals(result.tags, new String[]{"x", "tag"})
                && "root-default|tag".equals(result.note) && result.primaryRecord.status == 1
                && result.recordIndex.get("m").status == 10, "processDeepStruct");

        Holder<Long> total = new Holder<>();
        Holder<MiddleRecord> record = new Holder<>();
        Holder<RootEnvelope> envelope = new Holder<>();
        check("sum=5000000005".equals(p.computeWithOutParams(5, 5000000000L, "sum", total, nums, record, envelope))
                && total.value == 5000000005L && Arrays.equals(nums.value, new int[]{5, 6, 7})
                && record.value.recordId == total.value && Arrays.equals(envelope.value.primaryRecord.groupedLabels.get(5),
                new String[]{"sum", "seq"}), "computeWithOutParams");

        p.voidWithOutOnly("中文", 3, text, data);
        check("中文-中文-中文".equals(text.value) && Arrays.equals(data.value, new byte[]{0, 3, 127, -128, -1}),
                "voidWithOutOnly");
        Holder<Boolean> flag = new Holder<>();
        Holder<Integer> num = new Holder<>(), status = new Holder<>();
        Holder<Float> scalar = new Holder<>();
        LeafDetail probe = new LeafDetail();
        probe.iVal = 42;
        check(probe.optBool && probe.optNegInt == -42 && probe.optFloat == 2.5f
                && "default-leaf".equals(probe.optStr) && probe.optStatus == 2, "IDL defaults");
        for (int i = 0; i < 3; i++) {
            if (i > 0) {
                probe.optBool = false;
                probe.optNegInt = i == 1 ? 0 : 999;
                probe.optFloat = i == 1 ? 0 : -7.25f;
                probe.optStr = i == 1 ? "" : "custom-opt";
                probe.optStatus = i == 1 ? 0 : 11;
            }
            check(p.checkOptionalDefaults(probe, flag, num, scalar, text, status) == 42
                    && flag.value == probe.optBool && num.value == probe.optNegInt && scalar.value == probe.optFloat
                    && probe.optStr.equals(text.value) && status.value == probe.optStatus, "checkOptionalDefaults");
        }
        check(p.routeByKey("key", mid, text, record) == 237 && "key".equals(text.value)
                && record.value.recordId == 1234 && "中文".equals(record.value.primaryLeaf.strVal), "routeByKey");
        Holder<CommonMeta> latest = new Holder<>();
        CommonMeta other = new CommonMeta();
        other.traceId = "U";
        other.sourceLang = "android";
        other.timestampMs = 99;
        for (int value : new int[]{0, 11}) {
            other.status = value;
            int expected = value == 0 ? 1 : 10;
            CommonResult summary = p.batchAggregateCommon(new CommonMeta[]{meta, other}, 1, latest, status);
            check(status.value == expected && summary.status == expected && "T".equals(latest.value.traceId)
                    && summary.totalScore == 1001 && Arrays.equals(summary.traceIds, new String[]{"T", "U"})
                    && summary.langCounts.get("android") == 2, "batchAggregateCommon");
        }
    }

    public static void main(String[] args) {
        try (TarsClient client = new TarsClient(args[0], Integer.parseInt(args[1]),
                "InteropTest.ComplexServer.ComplexObj", 10000)) {
            client.ping();
            if ("1".equals(System.getenv("RPC_PUSH"))) {
                java.util.concurrent.BlockingQueue<PushNotice> pushes = new java.util.concurrent.LinkedBlockingQueue<>();
                client.setPushCallback(PushCallback.typed(PushNotice::new, pushes::offer));
                LeafDetail probe = new LeafDetail();
                probe.iVal = 42;
                probe.strVal = "interop-push-probe";
                if (new ComplexServicePrx(client).echoScalars(probe, new Holder<>()) != probe.iVal) throw new AssertionError("probe");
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
            exercise(new ComplexServicePrx(client));
        } catch (RuntimeException | AssertionError error) {
            // app_process normally sends uncaught exceptions only to logcat.
            error.printStackTrace(System.err);
            System.exit(1);
        }
        System.out.println("ANDROID_CLIENT_OK " + args[0] + ":" + args[1]);
    }
}
