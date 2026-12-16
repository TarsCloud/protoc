const rpc = require('@tars/rpc');
const assert = require('assert');
const dir = process.argv[2] + '/EchoTest';
if (process.argv[3]) {
    const api = require(dir + 'Proxy').StressTest;
    const proxy = new rpc.Communicator().stringToProxy(api.EchoTestProxy, process.argv[3]);
    proxy.echo('跨语言').then(({response}) => {
        assert.strictEqual(response.return, 0);
        assert.strictEqual(response.arguments.sOut, '跨语言');
        process.exit(0);
    }).catch(err => { console.error(err); process.exit(1); });
} else {
    const impl = require(dir).StressTest.EchoTestImp;
    impl.prototype.echo = (current, input) => current.sendResponse(0, input);
    const app = new rpc.server();
    app.initialize('./local.conf', server => {
        server.addServant(impl, 'StressTest.EchoTestServer.EchoTestObj');
    });
    app.start();
}
