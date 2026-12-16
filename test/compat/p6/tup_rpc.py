"""Run with generated Sample.py on PYTHONPATH and the installed TarsPython SDK."""
import json
from types import SimpleNamespace
from tars.core import tarscore as c, tarsconst
import Sample


class Echo:
    def echo(self, req, reply, current):
        reply.value = req.text
        return req.id


assert (tarsconst.TUPVERSION, tarsconst.JSONVERSION) == (3, 5)
msg = Sample.Msg()
msg.id, msg.text = 42, "你好"
for version in (2, 3, 5):
    if version == 5:
        data = json.dumps({"req": {"id": 42, "text": msg.text}}).encode()
    else:
        request = c.TarsUniPacket(version)
        request.put(Sample.Msg, "req", msg)
        data = request.encode_payload()
    response = []
    current = SimpleNamespace(getRequestVersion=lambda: version, getFuncName=lambda: "echo",
                              getRequestBuffer=lambda: data, isResponse=lambda: True)
    assert Sample._dispatch(Echo(), Sample._Echo_methods, current, SimpleNamespace(assign=response.append)) == 0
    if version == 5:
        result = json.loads(response[0])
        assert result["tars_ret"] == 42 and result["reply"] == msg.text
    else:
        reply = c.TarsUniPacket()
        reply.decode_payload(response[0], version)
        assert reply.get(c.int32, "") == 42 and reply.get(c.string, "reply") == msg.text
print("TUP v2/v3 and JSON v5 dispatch passed")
