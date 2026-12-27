"""The old Python runtime had a different import path and invocation signature."""
import sys
from types import ModuleType, SimpleNamespace

class Stream:
    def __init__(self, data=None):
        self.values = data or {}

    def write(self, coder, tag, value):
        self.values[tag] = value

    def getBuffer(self):
        return self.values

    def read(self, coder, tag, required, default=None):
        return self.values.get(tag, default)


class ServantProxy:
    TARSNORMAL = 0
    mapcls_context = dict

    def tars_invoke(self, mode, name, buf, ctx, status):
        assert (mode, name, buf[1].id, ctx, status) == (0, "echo", 42, {}, None)
        return SimpleNamespace(sBuffer={0: 42, 2: 'ok'})


sys.modules['tars'] = ModuleType('tars')
sys.modules['tars.__rpc'] = SimpleNamespace(ServantProxy=ServantProxy)
sys.modules['tars.core'] = SimpleNamespace(tarscore=SimpleNamespace(
    struct=object, int32=int, string=str, boolean=bool, int16=int, bytes=bytes,
    TarsInputStream=Stream, TarsOutputStream=Stream))
from com.qq.Demo.Sample import EchoProxy, Msg

m = Msg()
m.id = 42
assert issubclass(EchoProxy, ServantProxy)
assert EchoProxy().echo(m) == (42, 'ok')
assert m.toBuffer() == {0: 42, 1: ""}
copy = Msg()
copy.fromBuffer(m.toBuffer())
assert copy.id == 42
