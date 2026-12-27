# Python 2.7 and TarsTup tup-python (tars.__rpc).
import sys
from tars.core import Communicator
from com.qq.InteropTest.complex import ComplexServiceProxy

if not __debug__:
    raise RuntimeError("Legacy RPC probe requires Python assertions")
comm = Communicator()
try:
    obj = "InteropTest.ComplexServer.ComplexObj@tcp -h %s -p %s -t 5000" % tuple(sys.argv[1:])
    proxy = comm.stringToProxy(ComplexServiceProxy, obj)
    result = proxy.handleEnumAndConst(2, 1)
    assert result == (10, 10, 3, "ComplexInteropService"), result
    print("Legacy Python RPC passed")
finally:
    comm.terminate()
