import sys
from StressTest.EchoTest import EchoTest, EchoTestProxy
from tars.kernel import Application


class Echo(EchoTest):
    def initialize(self):
        pass

    def destroy(self):
        pass

    def echo(self, sIn, sOut, current):
        sOut.value = sIn
        return 0


class App(Application):
    def initialize(self):
        self.impl = Echo()
        self.addServant(self.impl, "StressTest.EchoTestServer.EchoTestObj")

    def destroyApp(self):
        pass


if sys.argv[1].startswith("--config"):
    app = App()
    app.main(sys.argv)
    app.waitForShutdown()
else:
    proxy = EchoTestProxy(sys.argv[1])
    result = proxy.echo("跨语言")
    assert result == (0, "跨语言"), result
