// Run the same assertions against JS bindings and independently compiled TS bindings.
const assert = require('node:assert/strict');
const rpc = require('@tars/rpc');
const S = require('@tars/stream');
const {BinBuffer} = S;
const [mode, host, port] = process.argv.slice(2);
const obj = 'InteropTest.ComplexServer.ComplexObj';
const endpoint = 'tcp -h ' + host + ' -p ' + port + ' -t 5000';

const list = (type, items) => {
    const value = new S.List(type);
    for (const item of items) value.push(item);
    return value;
};

async function exercise(api, proxy) {
    assert.equal((await proxy.tars_ping()).response.return, 0);
    const raw = Buffer.from([0, 128, 255]);
    const leaf = new api.LeafDetail().readFromObject({
        iVal: 42, uiVal: 3000000000, lVal: '9000000000999', strVal: '中文', binaryPayload: raw
    });
    if (process.env.RPC_PUSH === '1') {
        let accept;
        const received = new Promise(resolve => { accept = resolve; });
        proxy.setTypedPushCallback(api.PushNotice, accept);
        leaf.strVal = 'interop-push-probe';
        assert.equal((await proxy.echoScalars(leaf)).response.return, 42);
        const data = await Promise.race([received, new Promise((_, reject) =>
            setTimeout(() => reject(Error('missing push')), 3000).unref())]);
        assert.deepEqual(data.toObject(), {seq: 42, text: 'push'});
        leaf.strVal = '中文';
        console.log('RPC_PUSH_OK');
    }
    let {response: r} = await proxy.echoScalars(leaf);
    assert.equal(r.return, 42);
    assert.deepEqual(r.arguments.rsp.toObject(), {...leaf.toObject(), iVal: 43, uiVal: 3000000001, strVal: 'echo:中文'});
    r = (await proxy.processBinaryAndVectors(new BinBuffer(raw), list(S.Int32, [-2, 3]),
        list(S.String, ['a', '中']), list(api.LeafDetail, [leaf]))).response;
    assert.equal(r.return, 8);
    assert.deepEqual(r.arguments.reversedBytes.toNodeBuffer(), Buffer.from([255, 128, 0]));
    assert.deepEqual(r.arguments.doubledNumbers.toObject(), [-4, 6]);
    assert.deepEqual(r.arguments.taggedTexts.toObject(), ['v:a', 'v:中']);
    assert.deepEqual(r.arguments.outLeaves.toObject(), [leaf.toObject()]);
    const mid = new api.MiddleRecord().readFromObject({
        recordId: '1234', status: 10, commonMeta: {traceId: 'T', sourceLang: 'js', timestampMs: '5000000000'},
        primaryLeaf: leaf.toObject(), groupedLabels: {5: ['x', 'y']}, namedLeaves: {k: leaf.toObject()}
    });
    mid.commonMeta.headers.insert('a', 'b');
    r = (await proxy.transformNestedMaps(mid.commonMeta.headers, mid.groupedLabels, mid.namedLeaves)).response;
    assert.equal(r.return, 3);
    assert.deepEqual(r.arguments.outStrMap.toObject(), {a: 'b', server_echo: 'ok'});
    assert.deepEqual(r.arguments.outGroupedMap.toObject(), mid.groupedLabels.toObject());
    assert.deepEqual(r.arguments.outLeafMap.toObject(), mid.namedLeaves.toObject());
    const root = new api.RootEnvelope().readFromObject({
        envelopeId: 'R', schemaVersion: 3, primaryRecord: mid.toObject(), historyRecords: [mid.toObject()],
        recordIndex: {m: mid.toObject()}, tags: ['x'], envelopeMeta: mid.commonMeta.toObject()
    });
    r = (await proxy.processDeepStruct(root, 'tag')).response;
    assert.equal(r.arguments.totalLeafCount, 6);
    const expected = root.toObject();
    expected.primaryRecord.status = 1;
    expected.tags.push('tag');
    expected.note = 'root-default|tag';
    assert.deepEqual(r.return.toObject(), expected);
    r = (await proxy.computeWithOutParams(5, "5000000000", 'sum')).response;
    assert.equal(r.return, 'sum=5000000005');
    assert.equal(r.arguments.sumOut, "5000000005");
    assert.deepEqual(r.arguments.sequenceOut.toObject(), [5, 6, 7]);
    assert.equal(r.arguments.middleOut.recordId, '5000000005');
    assert.deepEqual(r.arguments.rootOut.primaryRecord.groupedLabels.toObject(), {5: ['sum', 'seq']});
    assert.equal(r.arguments.rootOut.toObject().historyRecords[0].primaryLeaf.uiVal, 3000000100);
    for (const delta of ['9007199254740993', '-9007199254740993']) {
        const exact = (await proxy.computeWithOutParams(2, delta, 'exact')).response;
        const total = String(BigInt(delta) + 2n);
        assert.equal(exact.return, 'exact=' + total);
        assert.equal(exact.arguments.sumOut, total);
        assert.equal(exact.arguments.middleOut.recordId, total);
    }
    r = (await proxy.routeByKey('key', mid)).response;
    assert.equal(r.return, 237);
    assert.equal(r.arguments.echoedRouteKey, 'key');
    assert.deepEqual(r.arguments.echoedRecord.toObject(), mid.toObject());
    const {CommonMeta} = require('./commonTars').InteropCommon;
    for (const status of [0, 11]) {
        const other = new CommonMeta().readFromObject({traceId: 'U', sourceLang: 'js', timestampMs: '99', status});
        r = (await proxy.batchAggregateCommon(list(CommonMeta, [mid.commonMeta, other]), 1)).response;
        assert.equal(r.arguments.overallStatus, status ? 10 : 1);
        assert.deepEqual(r.arguments.latestMeta.toObject(), mid.commonMeta.toObject());
        assert.deepEqual(r.return.toObject(), {status: status ? 10 : 1, processedCount: 2, totalScore: '1001',
            summary: 'count=2,score=1001,tag=interop-common-v1', traceIds: ['T', 'U'], langCounts: {js: 2}});
    }
}

async function client() {
    const api = require('./complexProxy').InteropTest;
    const proxy = rpc.client.stringToProxy(api.ComplexServiceProxy, obj + '@' + endpoint);
    if (mode === 'tup') proxy.setVersion(S.Tup.TUP_SIMPLE);
    await exercise(api, proxy);
    for (const step of [0, 1]) {
        const {response} = await proxy.handleEnumAndConst(2, step);
        assert.equal(response.return, step ? 10 : 2);
        assert.deepEqual(response.arguments, {nextStatus: 10, schemaVersion: 3, serviceName: 'ComplexInteropService'});
    }
    const {response} = await proxy.voidWithOutOnly('中文', 3);
    assert.equal(response.arguments.resultText, '中文-中文-中文');
    assert.deepEqual(response.arguments.checksumBytes.toNodeBuffer(), Buffer.from([0, 3, 127, 128, 255]));
    const probe = new api.LeafDetail();
    probe.iVal = 303;
    for (const [flag, num, val, text, status] of [
        [true, -42, 2.5, 'default-leaf', 2], [false, 0, 0, '', 0], [false, 999, -7.25, 'custom-opt', 11]
    ]) {
        if (!flag) Object.assign(probe, {optBool: flag, optNegInt: num, optFloat: val, optStr: text, optStatus: status});
        const {response} = await proxy.checkOptionalDefaults(probe);
        assert.equal(response.return, 303);
        assert.deepEqual(response.arguments, {seenOptBool: flag, seenOptNegInt: num, seenOptFloat: val,
                                             seenOptStr: text, seenOptStatus: status});
    }
}

function server() {
    const {ComplexServiceImp, PushNotice} = require('./complex').InteropTest;
    class Service extends ComplexServiceImp {
        echoScalars(current, req) {
            if (req.strVal === 'interop-push-probe') {
                const notice = new PushNotice().readFromObject({seq: req.iVal, text: 'push'});
                current.sendPushResponse(notice.toBinBuffer().toNodeBuffer(), 'onNotice');
            }
            if (req.strVal === 'interop-oneway-probe') console.error('RPC_ONEWAY_EXECUTED');
            const code = req.iVal++;
            req.uiVal++;
            req.strVal = 'echo:' + req.strVal;
            current.sendResponse(code, req);
        }
        processBinaryAndVectors(current, raw, nums, words, leaves) {
            const reversed = Buffer.from(raw.toNodeBuffer()).reverse();
            const doubled = list(S.Int32, nums.toObject().map(n => n * 2));
            const tagged = list(S.String, words.toObject().map(w => 'v:' + w));
            current.sendResponse(raw.length + nums.length + words.length + leaves.length,
                new BinBuffer(reversed), doubled, tagged, leaves);
        }
        transformNestedMaps(current, labels, groups, items) {
            const count = labels.size() + groups.size() + items.size();
            labels.insert('server_echo', 'ok');
            current.sendResponse(count, labels, groups, items);
        }
        processDeepStruct(current, root, tag) {
            const obj = root.toObject();
            const records = [obj.primaryRecord, ...obj.historyRecords, ...Object.values(obj.recordIndex)];
            const count = records.reduce((n, m) => n + 1 + m.extraLeaves.length + Object.keys(m.namedLeaves).length, 0);
            root.tags.push(tag);
            root.note += '|' + tag;
            root.primaryRecord.status = 1;
            current.sendResponse(root, count);
        }
        computeWithOutParams(current, base, delta, label) {
            const {MiddleRecord, RootEnvelope} = require('./complex').InteropTest;
            const sum = String(BigInt(base) + BigInt(delta));
            const leaf = {flag: true, bVal: 7, ubVal: 200, sVal: -300, usVal: 40000, iVal: base,
                uiVal: 3000000100, lVal: String(sum), fVal: 1.25, dVal: 2.5, strVal: label,
                binaryPayload: Buffer.from([1, 2, 127, 128, 255])};
            const meta = {traceId: 'out-' + label, sourceLang: 'server', timestampMs: String(sum),
                status: 1, priority: 9, headers: {src: 'compute'}};
            const mid = {recordId: String(sum), category: label, status: 1, commonMeta: meta, primaryLeaf: leaf,
                extraLeaves: [leaf], namedLeaves: {primary: leaf}, groupedLabels: {[base]: [label, 'seq']}};
            const root = new RootEnvelope().readFromObject({envelopeId: 'root-' + label, schemaVersion: 3,
                primaryRecord: mid, historyRecords: [mid], recordIndex: {main: mid}, envelopeMeta: meta,
                tags: [label, 'computed'], note: 'computed:' + label});
            current.sendResponse(label + '=' + sum, sum, list(S.Int32, [base, base + 1, base + 2]),
                new MiddleRecord().readFromObject(mid), root);
        }
        routeByKey(current, key, record) {
            current.sendResponse(Buffer.byteLength(key) + Number(BigInt(record.recordId) % 1000n), key, record);
        }
        batchAggregateCommon(current, batch, target) {
            const {CommonMeta, CommonResult} = require('./commonTars').InteropCommon;
            const result = new CommonResult();
            let latest = new CommonMeta(), score = 1, status = batch.length ? target : 11;
            const counts = new Map();
            for (const m of batch.value) {
                if (!result.processedCount || BigInt(m.timestampMs) >= BigInt(latest.timestampMs)) latest = m;
                result.processedCount++;
                result.traceIds.push(m.traceId);
                score += 100 * m.priority;
                counts.set(m.sourceLang, (counts.get(m.sourceLang) || 0) + 1);
                if (m.status) status = 10;
            }
            for (const [lang, count] of counts) result.langCounts.insert(lang, count);
            result.status = status;
            result.totalScore = String(score);
            result.summary = 'count=' + result.processedCount + ',score=' + score + ',tag=interop-common-v1';
            current.sendResponse(result, latest, status);
        }
        handleEnumAndConst(current, status, step) {
            const next = ({0: 1, 1: 2, 2: 10, 10: 11, 11: 99})[status] || 0;
            current.sendResponse(step > 0 ? next : status, next, 3, 'ComplexInteropService');
        }
        voidWithOutOnly(current, key, count) {
            current.sendResponse(Array(count).fill(key).join('-'), new BinBuffer(Buffer.from([0, count & 127, 127, 128, 255])));
        }
        checkOptionalDefaults(current, p) {
            current.sendResponse(p.iVal, p.optBool, p.optNegInt, p.optFloat, p.optStr, p.optStatus);
        }
    }
    const option = new rpc.server.BindAdapterOption();
    Object.assign(option, {endpoint, name: obj + 'Adapter', servant: obj, handleImp: Service});
    rpc.server.createServer().start(option);
}

if (mode === 'server') server();
else client().then(() => {
    console.log(process.argv[5].toUpperCase() + '_CLIENT_OK ' + host + ':' + port);
    process.exit(0);
}, error => { console.error(error); process.exit(1); });
