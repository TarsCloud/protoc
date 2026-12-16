"""Shared RPC cases using the generated TarsPython proxy and servant."""
import os
import queue
import sys
from pathlib import Path
from tars.kernel import Application
from tars.core import tarscore as types
from InteropCommon.common import CommonMeta, CommonResult
from InteropTest.complex import PushNotice, ComplexService, ComplexServiceProxy, LeafDetail, MiddleRecord, RootEnvelope

OBJ = "InteropTest.ComplexServer.ComplexObj"


def check(actual, expected):
    if actual != expected:
        raise AssertionError(f"{actual!r} != {expected!r}")


def make(cls, **values):
    obj = cls()
    for name, value in values.items():
        field = getattr(obj, name)
        if isinstance(field, list):
            field.extend(value)
        elif isinstance(field, dict):
            field.update(value)
        else:
            setattr(obj, name, value)
    return obj


strings = types.vctclass(types.string)
ints = types.vctclass(types.int32)
leaves = types.vctclass(LeafDetail)
metadata = types.vctclass(CommonMeta)


def exercise(proxy):
    proxy.prx.tars_ping()
    raw = bytes([0, 128, 255])
    leaf = make(LeafDetail, iVal=42, uiVal=3000000000, lVal=9000000000999,
                strVal="中文", binaryPayload=raw)
    if os.getenv("RPC_PUSH") == "1":
        pushes = queue.Queue()

        proxy.tars_set_push_callback(pushes.put, PushNotice)
        leaf.strVal = "interop-push-probe"
        check(proxy.echoScalars(leaf)[0], 42)
        msg = pushes.get(timeout=3)
        check((msg.seq, msg.text), (42, "push"))
        leaf.strVal = "中文"
        print("RPC_PUSH_OK", flush=True)
    code, echo = proxy.echoScalars(leaf)
    check((code, echo.iVal, echo.uiVal, echo.lVal, echo.strVal, echo.binaryPayload),
          (42, 43, 3000000001, 9000000000999, "echo:中文", raw))
    code, data, nums, words, items = proxy.processBinaryAndVectors(
        raw, ints([-2, 3]), strings(["a", "中"]), leaves([leaf]))
    check((code, data, nums, words, items[0].toBuffer()), (8, raw[::-1], [-4, 6], ["v:a", "v:中"], leaf.toBuffer()))
    groups = MiddleRecord.mapcls_groupedLabels({5: strings(["x", "y"])})
    code, labels, grouped, named = proxy.transformNestedMaps(
        CommonMeta.mapcls_headers({"a": "b"}), groups, MiddleRecord.mapcls_namedLeaves({"k": leaf}))
    check((code, labels, grouped, named["k"].toBuffer()), (3, {"a": "b", "server_echo": "ok"}, groups, leaf.toBuffer()))
    meta = make(CommonMeta, traceId="T", sourceLang="py", timestampMs=5000000000)
    mid = make(MiddleRecord, recordId=1234, status=10, commonMeta=meta, primaryLeaf=leaf, groupedLabels=groups)
    root = make(RootEnvelope, envelopeId="R", schemaVersion=3, primaryRecord=mid,
                historyRecords=[mid], recordIndex={"m": mid}, tags=["x"], envelopeMeta=meta)
    result, count = proxy.processDeepStruct(root, "tag")
    check((count, result.tags, result.note, result.primaryRecord.status, result.recordIndex["m"].status,
           result.historyRecords[0].primaryLeaf.strVal), (3, ["x", "tag"], "root-default|tag", 1, 10, "中文"))
    text, total, seq, record, result = proxy.computeWithOutParams(5, 5000000000, "sum")
    check((text, total, seq, record.recordId, result.primaryRecord.groupedLabels[5],
           result.historyRecords[0].primaryLeaf.uiVal), ("sum=5000000005", 5000000005, [5, 6, 7],
                                                      5000000005, ["sum", "seq"], 3000000100))
    code, key, echoed = proxy.routeByKey("key", mid)
    check((code, key, echoed.toBuffer()), (237, "key", mid.toBuffer()))
    for status, expected in [(0, 1), (11, 10)]:
        other = make(CommonMeta, traceId="U", sourceLang="py", timestampMs=99, status=status)
        result, latest, overall = proxy.batchAggregateCommon(metadata([meta, other]), 1)
        check((overall, result.status, result.totalScore, result.traceIds, result.langCounts, latest.traceId,
               result.summary), (expected, expected, 1001, ["T", "U"], {"py": 2}, "T",
                                 "count=2,score=1001,tag=interop-common-v1"))


def client(host, port):
    proxy = ComplexServiceProxy(f"{OBJ}@tcp -h {host} -p {port} -t 5000")
    exercise(proxy)
    for step in (0, 1):
        check(proxy.handleEnumAndConst(2, step), (10 if step else 2, 10, 3, "ComplexInteropService"))
    check(proxy.voidWithOutOnly("中文", 3), ("中文-中文-中文", bytes([0, 3, 127, 128, 255])))
    probe = LeafDetail()
    probe.iVal = 303
    check(proxy.checkOptionalDefaults(probe), (303, True, -42, 2.5, "default-leaf", 2))
    for values in [(False, 0, 0.0, "", 0), (False, 999, -7.25, "custom-opt", 11)]:
        probe.optBool, probe.optNegInt, probe.optFloat, probe.optStr, probe.optStatus = values
        check(proxy.checkOptionalDefaults(probe), (303, *values))


class Service(ComplexService):
    def initialize(self):
        pass

    def destroy(self):
        pass

    def echoScalars(self, req, rsp, current):
        if req.strVal == "interop-push-probe":
            current.sendPushResponse(0, "onNotice", make(PushNotice, seq=req.iVal, text="push").toBuffer())
        if req.strVal == "interop-oneway-probe":
            print("RPC_ONEWAY_EXECUTED", file=sys.stderr, flush=True)
        rsp.__dict__.update(req.__dict__)
        rsp.iVal += 1
        rsp.uiVal += 1
        rsp.strVal = "echo:" + req.strVal
        return req.iVal

    def processBinaryAndVectors(self, raw, nums, words, items, data, doubled, tagged, copied, current):
        current.setResponse(False)
        self.async_response_processBinaryAndVectors(
            current, len(raw) + len(nums) + len(words) + len(items), raw[::-1],
            ints(n * 2 for n in nums), strings("v:" + word for word in words), items)

    def transformNestedMaps(self, labels, groups, items, out_labels, out_groups, out_items, current):
        out_labels.clear()
        out_groups.clear()
        out_items.clear()
        out_labels.update(labels)
        out_labels["server_echo"] = "ok"
        out_groups.update(groups)
        out_items.update(items)
        return len(labels) + len(groups) + len(items)

    def processDeepStruct(self, req, tag, count, current):
        records = [req.primaryRecord, *req.historyRecords, *req.recordIndex.values()]
        count.value = sum(1 + len(r.extraLeaves) + len(r.namedLeaves) for r in records)
        req.tags.append(tag)
        req.note += "|" + tag
        req.primaryRecord.status = 1
        return req

    def computeWithOutParams(self, base, delta, label, total, sequence, mid, root, current):
        value = base + delta
        total.value = value
        # A reused Holder can arrive with a previous result. Replace its contents.
        sequence[:] = [base, base + 1, base + 2]
        leaf = make(LeafDetail, flag=True, bVal=7, ubVal=200, sVal=-300, usVal=40000, iVal=base,
                    uiVal=3000000100, lVal=value, fVal=1.25, dVal=2.5, strVal=label,
                    binaryPayload=bytes([1, 2, 127, 128, 255]))
        meta = make(CommonMeta, traceId="out-" + label, sourceLang="server", timestampMs=value,
                    status=1, priority=9, headers={"src": "compute"})
        mid.__dict__.update(make(MiddleRecord, recordId=value, category=label, status=1,
                                 commonMeta=meta, primaryLeaf=leaf, extraLeaves=[leaf],
                                 namedLeaves={"primary": leaf}, groupedLabels={base: strings([label, "seq"])}).__dict__)
        root.__dict__.update(make(RootEnvelope, envelopeId="root-" + label, schemaVersion=3,
                                  primaryRecord=mid, historyRecords=[mid], recordIndex={"main": mid},
                                  envelopeMeta=meta, tags=[label, "computed"], note="computed:" + label).__dict__)
        return f"{label}={value}"

    def routeByKey(self, key, record, echoed, out_record, current):
        current.setResponse(False)
        self.async_response_routeByKey(current, len(key.encode()) + record.recordId % 1000, key, record)

    def batchAggregateCommon(self, batch, target, latest, overall, current):
        if batch:
            latest.__dict__.update(max(reversed(batch), key=lambda m: m.timestampMs).__dict__)
        overall.value = 11 if not batch else (10 if any(m.status for m in batch) else target)
        score = 1 + 100 * sum(m.priority for m in batch)
        result = make(CommonResult, status=overall.value, processedCount=len(batch), totalScore=score,
                      summary=f"count={len(batch)},score={score},tag=interop-common-v1")
        for m in batch:
            result.traceIds.append(m.traceId)
            result.langCounts[m.sourceLang] = result.langCounts.get(m.sourceLang, 0) + 1
        return result

    def handleEnumAndConst(self, status, step, nxt, version, name, current):
        value = {0: 1, 1: 2, 2: 10, 10: 11, 11: 99}.get(status, 0)
        current.setResponse(False)
        self.async_response_handleEnumAndConst(current, value if step > 0 else status,
                                              value, 3, "ComplexInteropService")

    def voidWithOutOnly(self, key, count, text, checksum, current):
        current.setResponse(False)
        self.async_response_voidWithOutOnly(current, "-".join([key] * count),
                                            bytes([0, count & 127, 127, 128, 255]))

    def checkOptionalDefaults(self, p, flag, num, val, text, status, current):
        current.setResponse(False)
        self.async_response_checkOptionalDefaults(current, p.iVal, p.optBool, p.optNegInt,
                                                 p.optFloat, p.optStr, p.optStatus)


class Server(Application):
    def initialize(self):
        self.service = Service()
        self.addServant(self.service, OBJ)

    def destroyApp(self):
        pass


if __name__ == "__main__":
    mode, host, port = sys.argv[1:]
    if mode == "client":
        client(host, port)
        print(f"PYTHON_CLIENT_OK {host}:{port}")
    else:
        Path("server.conf").write_text(f"""<tars>
<application>
<server>
app=InteropTest
server=ComplexServer
localip={host}
basepath=.
datapath=.
logpath=.
closecout=0
<{OBJ}Adapter>
allow
maxconns=100
queuecap=500
queuetimeout=10000
endpoint=tcp -h {host} -p {port} -t 60000
protocol=tars
servant={OBJ}
threads=1
</{OBJ}Adapter>
</server>
<client>
</client>
</application>
</tars>
""")
        app = Server()
        app.main([sys.argv[0], "--config=server.conf"])
        app.waitForShutdown()
