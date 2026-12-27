"""Named protocol probes against the live server from run_4x4.sh --protocols."""
import json
import socket
import struct
import sys

from tars.core import tarscore as c

OBJ = 'InteropTest.ComplexServer.ComplexObj'
ENUM = 'handleEnumAndConst'
ARGS = dict(inputStatus=2, step=1)
EXPECTED = [10, 10, 3, 'ComplexInteropService']


def exchange(packet):
    with socket.create_connection((host, port), timeout=5) as sock:
        sock.sendall(packet)
        with sock.makefile('rb') as stream:
            header = stream.read(4)
            size, = struct.unpack('!I', header)
            assert 4 <= size <= 1024 * 1024, size
            body = stream.read(size - 4)
            assert len(body) == size - 4
            return header + body


def tup(version, args):
    req = c.TarsUniPacket(version)
    req.requestid, req.servant, req.func = 23, OBJ, ENUM
    for name, value in args.items():
        req.put(c.int32, name, value)
    frame = exchange(req.encode())
    assert c.TarsInputStream(frame[4:]).read(c.int16, 1, True) == version
    rsp = c.TarsUniPacket()
    rsp.decode(frame)
    assert rsp.requestid == 23
    if not args or (version == 2 and lang not in ('node', 'typescript', 'java', 'kotlin')):
        assert rsp.result_code == -1, (version, rsp.result_code)
        return
    assert rsp.result_code == 0, rsp.result_desc
    values = [rsp.get(c.int32, k) for k in ('', 'nextStatus', 'schemaVersion')]
    assert values + [rsp.get(c.string, 'serviceName')] == EXPECTED


def json_call(method, args, error=0):
    attrs = c.mapclass(c.string, c.string)
    out = c.TarsOutputStream()
    fields = [(c.int16, 5), (c.int8, 0), (c.int32, 0), (c.int32, 24), (c.string, OBJ),
              (c.string, method), (c.bytes, json.dumps(args).encode()), (c.int32, 3000),
              (attrs, {}), (attrs, {})]
    for tag, (coder, value) in enumerate(fields, 1):
        out.write(coder, tag, value)
    data = out.getBuffer()
    frame = exchange(struct.pack('!I', len(data) + 4) + data)
    rsp = c.TarsInputStream(frame[4:])
    assert rsp.read(c.int16, 1, True) == 5
    assert rsp.read(c.int32, 3, True) == 24
    code = rsp.read(c.int32, 5, True)
    assert code == error, (method, code)
    if not error:
        return json.loads(rsp.read(c.bytes, 6, True))


def check():
    # A rejected frame must leave the service usable.
    tup(2, ARGS)
    if lang in ('java', 'kotlin'):
        tup(3, {})
        json_call(ENUM, {}, -1)
    if lang == 'java':
        async_args = dict(inputStatus=2, step=12345)
        tup(3, async_args)
        result = json_call(ENUM, async_args)
        assert [result[k] for k in ('tars_ret', 'nextStatus', 'schemaVersion', 'serviceName')] == EXPECTED
    tup(3, ARGS)
    result = json_call(ENUM, ARGS)
    assert [result[k] for k in ('tars_ret', 'nextStatus', 'schemaVersion', 'serviceName')] == EXPECTED
    if lang == 'php':
        assert result[''] == result['tars_ret']
    result = json_call('computeWithOutParams', dict(baseInt=17, deltaLong=5000000000, label='calc'))
    assert result['tars_ret'] == 'calc=5000000017'
    assert result['sumOut'] == ('5000000017' if lang in ('node', 'typescript') else 5000000017)
    assert result['sequenceOut'] == [17, 18, 19]
    if lang == 'python':
        assert result['middleOut']['primaryLeaf']['binaryPayload'] == [1, 2, 127, 128, 255]
        assert result['rootOut']['recordIndex']['main']['extraLeaves'][0]['binaryPayload'] == [1, 2, 127, 128, 255]
    # JS exact-long bindings exchange decimal strings. Other bindings use
    # integral JSON tokens. Assert both the wire type and the exact digits.
    for delta in (9007199254740993, -9007199254740993):
        as_string = lang in ('node', 'typescript')
        result = json_call('computeWithOutParams', dict(
            baseInt=2, deltaLong=str(delta) if as_string else delta, label='exact'))
        total = delta + 2
        assert result['tars_ret'] == 'exact=' + str(total), (lang, result['tars_ret'])
        expected = str(total) if as_string else total
        assert type(result['sumOut']) is type(expected) and result['sumOut'] == expected, (lang, result['sumOut'])
    leaf = dict(flag=True, bVal=7, ubVal=200, sVal=-300, usVal=40000, iVal=303,
                uiVal=3000000100, lVal=5000000000, fVal=1.25, dVal=2.5, strVal='test')
    result = json_call('checkOptionalDefaults', dict(probe=leaf))
    keys = ('tars_ret', 'seenOptBool', 'seenOptNegInt', 'seenOptFloat', 'seenOptStr', 'seenOptStatus')
    assert [result[k] for k in keys] == [303, True, -42, 2.5, 'default-leaf', 2]
    if lang in ('php', 'python', 'java', 'kotlin'):
        result = json_call('voidWithOutOnly', dict(inputKey='a', repeatCount=2))
        assert 'tars_ret' not in result and '' not in result and result['resultText'] == 'a-a', result
        assert [b & 255 for b in result['checksumBytes']] == [0, 2, 127, 128, 255]
    if lang in ('python', 'java', 'kotlin'):
        for raw in ([], [0, 128, 255]):
            leaf['binaryPayload'] = raw
            result = json_call('processBinaryAndVectors',
                               dict(rawBytes=raw, numbers=[-2, 3], texts=[], leaves=[leaf]))
            assert result['doubledNumbers'] == [-4, 6]
            assert bytes(b & 255 for b in result['reversedBytes']) == bytes(reversed(raw))
            assert bytes(b & 255 for b in result['outLeaves'][0]['binaryPayload']) == bytes(raw)
    print(lang, 'TUP v2/v3 and JSON v5 passed')


if __name__ == '__main__':
    if not __debug__:
        raise RuntimeError('Protocol probes require Python assertions')
    lang, host, port = sys.argv[1:]
    port = int(port)
    check()
