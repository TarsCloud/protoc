"""Check the actual TarsCpp packet boundary used by TarsPython."""
import json
import socket
import struct
import sys

from Test.Hello import TestReq, TestRsp
from tars.core import tarscore as c


def exchange(frame):
    with socket.create_connection(("127.0.0.1", int(sys.argv[1])), timeout=5) as conn:
        conn.sendall(frame)
        with conn.makefile("rb") as reader:
            header = reader.read(4)
            length, = struct.unpack("!I", header)
            assert 4 <= length <= 1024 * 1024
            return header + reader.read(length - 4)


req = TestReq()
req.a, req.b = 11, 31
tup = c.TarsUniPacket()
tup.requestid, tup.servant, tup.func = 23, "Test.HelloServer.HelloObj", "test"
tup.put(TestReq, "req", req)
reply = c.TarsUniPacket()
reply.decode(exchange(tup.encode()))
assert reply.requestid == 23 and reply.result_code == 0
assert reply.get(c.int32, "") == 0 and reply.get(TestRsp, "rsp").c == 42

stream = c.TarsOutputStream()
attrs = c.mapclass(c.string, c.string)
for tag, (coder, value) in enumerate([
    (c.int16, 5), (c.int8, 0), (c.int32, 0), (c.int32, 24),
    (c.string, tup.servant), (c.string, tup.func),
    (c.bytes, b'{"req":{"a":11,"b":31}}'), (c.int32, 3000),
    (attrs, {}), (attrs, {}),
], 1):
    stream.write(coder, tag, value)
body = stream.getBuffer()
response = exchange(struct.pack("!I", len(body) + 4) + body)
reader = c.TarsInputStream(response[4:])
assert reader.read(c.int32, 3, True) == 24
assert reader.read(c.int32, 5, True) == 0
out = json.loads(reader.read(c.bytes, 6, True))
assert out["rsp"]["c"] == 42 and out["tars_ret"] == 0
print("Live Python TUP v3 and JSON v5 RPC passed")
