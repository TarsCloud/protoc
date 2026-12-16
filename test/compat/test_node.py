"""Run in the workspace with TARSC_EXECUTABLE and NODE_TEST_ROOT (npm prefix)."""
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
from test_go_python import legacy_env, legacy_tool, port, root, run, server


def check(work, prefix):
    tool = os.environ['TARSC_EXECUTABLE']
    fixtures = root / "protoc/test/compat/p6"
    run(work, tool, "--compat=tars2node", "--dir=codec", fixtures / "Codec.tars",
        fixtures / "Defaults.tars", fixtures / "More.tars")
    shutil.copyfile(fixtures / "node_codec.cjs", work / "codec.cjs")
    run(work, "node", "codec.cjs", work / "codec")
    sdk = os.getenv('TARSC_TEST_SDK')
    script_env = legacy_env() if sdk else os.environ
    proxy = work / 'proxy'
    shutil.copytree(root / 'web/rpc/proxy', proxy, ignore=shutil.ignore_patterns('tarsc-sdk'))
    shutil.copytree(proxy, work / 'baseline')
    generated = [p for p in proxy.rglob('*.js') if p.stem.endswith(('Proxy', 'Tars'))]
    saved = {p: p.read_bytes() for p in proxy.rglob('*') if p.is_file() and p not in generated}
    for p in generated:
        p.unlink()
    if sdk:
        run(work, 'sh', proxy / 'scripts/install-tarsc.sh', '--resolve', env=script_env)
    for d in [proxy, proxy / 'getservant/lib']:
        run(work, 'sh', d / 'create.sh', env=script_env)
    assert all(p.read_bytes() == data for p, data in saved.items())
    assert len(generated) == 7 and all(p.is_file() for p in generated)
    run(work, 'node', '-e', """
const assert = require('assert');
const S = require('@tars/stream');
// BIN-15 removes optional scalar defaults. Pin the complete remaining payloads
// and check both versions can read each other's original bytes.
const canonical = {
    'AdminRegProxy.js/TaskItemReq':'880c',
    'AdminRegProxy.js/TaskItemRsp':'0a880c0b',
    'AdminRegProxy.js/TaskReq':'090c2001',
    'AdminRegProxy.js/TaskRsp':'090c2001',
    'ConfigFProxy.js/ConfigInfo':'0600160026003c',
    'ConfigFProxy.js/GetConfigListInfo':'0600',
    'MonitorQueryProxy.js/MonitorQueryRsp':'0c26003c4c590c680c',
    'NodeDescriptorTars.js/LoadInfo':'0c1c2c',
    'NodeDescriptorTars.js/PatchInfo':'0c1c2c36004600',
    'NodeDescriptorTars.js/NodeInfo':'0600160026003c4c5600',
    'NodeDescriptorTars.js/ServerStateInfo':'0c1c',
    'NodeDescriptorTars.js/PatchRequest':'0600160026003600460056006600760086009600',
    'PatchProxy.js/FileInfo':'06001c2001',
    'PatchProxy.js/PatchImage':'',
    'EndpointFTars.js/EndpointF':'06001c2c3c'
};
for (const file of process.argv.slice(1)) {
    const api = require(file).tars;
    const legacy = require(file.replace('/proxy/', '/baseline/')).tars;
    for (const [name, original] of Object.entries(legacy)) {
        const C = api[name];
        assert(C, name);
        if (name.endsWith('Proxy')) {
            for (const method of Object.keys(original)) assert.deepStrictEqual(C[method],original[method]);
            for (const method of Object.keys(original.prototype)) assert.equal(typeof C.prototype[method], 'function');
        } else if (typeof original === 'object') {
            for (const key of Object.keys(original)) {
                if (typeof original[key] === 'function') assert.equal(typeof C[key], 'function');
                else assert.strictEqual(C[key], original[key]);
            }
        }
        if (!C._readFrom) continue;
        const a = new C();
        const prior = new original();
        assert.deepStrictEqual(a.toObject(), prior.toObject());
        const id = require('path').basename(file) + '/' + name;
        const expected = canonical[id] ?? prior.toBinBuffer().toNodeBuffer().toString('hex');
        assert.strictEqual(a.toBinBuffer().toNodeBuffer().toString('hex'), expected, id);
        delete canonical[id];
        assert.deepStrictEqual(C._readFrom(new S.TarsInputStream(prior.toBinBuffer())).toObject(), prior.toObject());
        assert.deepStrictEqual(original._readFrom(new S.TarsInputStream(a.toBinBuffer())).toObject(), a.toObject());
        const b = C._readFrom(new S.TarsInputStream(a.toBinBuffer()));
        assert.deepStrictEqual(a.toObject(), b.toObject());
    }
}
assert.deepStrictEqual(Object.keys(canonical), []);
const t = require('./proxy/MonitorQueryProxy').tars;
const req = new t.MonitorQueryReq().readFromObject({conditions:[{field:'中文',op:t.OP.GT,val:'1'}]});
assert.equal(t.MonitorQueryReq.create(new S.TarsInputStream(req.toBinBuffer())).conditions.value[0].field,'中文');
require('./proxy/getservant/lib/getEndpoint');
""", *generated)
    sample = root / 'nodejs/rpc/examples/rpc-tars/demo.1/server.node.1'
    for f in ('NodeTars.tars', 'NodeTarsImp.js'):
        shutil.copy(sample / f, work)
    for language, folder in [('javascript','protocol'), ('typescript','src/protocol')]:
        dest = work / language
        shutil.copytree(root / 'nodejs/nodetools-cli/templates' / language / 'tars',dest)
        for path in [dest / 'generate.cjs', dest / 'package.json']:
            path.write_text(path.read_text().replace('$'+'{TARSFILE_NAME}', 'NodeTars').replace('$'+'{SERVER}', 'demo'))
        shutil.copy(work / 'NodeTars.tars',dest / folder)
        package = dest / 'node_modules/@tars/nodetools-cli'
        package.mkdir(parents=True)
        cli = root / 'nodejs/nodetools-cli'
        for file in ['package.json', 'tarsc.lock']:
            shutil.copy(cli / file, package)
        shutil.copytree(cli / 'scripts', package / 'scripts')
        run(dest, 'npm','run','generate', env=script_env)
        assert (dest / folder / ('NodeTarsImp.' + ('js' if language=='javascript' else 'ts'))).exists()
    def gen(*args):
        run(work, tool, '--compat=tars2node', *args, stdout=subprocess.DEVNULL)
    gen('--server', 'NodeTars.tars')
    gen('--client', '--dts', 'NodeTars.tars')
    assert (work / 'NodeTarsImp.js').read_bytes() == (sample / 'NodeTarsImp.js').read_bytes()
    gen('--client', '--ts', '--dir=ts', 'NodeTars.tars')
    run(work, tool, '--typescript_out=ts', '--typescript_opt=runtime=tars,server=true', 'NodeTars.tars')
    lib = proxy / 'getservant/lib'
    gen('--ts', '--dir=ts', lib / 'EndpointF.tars')
    gen('--ts', '--client', '--dir=ts', lib / 'QueryF.tars')
    (work / 'use.ts').write_text('''
import { tars } from "./ts/QueryFProxy";
import { tars as js } from "./NodeTarsProxy";
import * as base from "./ts/NodeTars";
class Existing extends base.tars.NodeTarsImp {
    getall(current: base.tars.NodeTarsImp.getallCurrent, user: base.tars.User_t, result: base.tars.Result_t) {
        result.id = user.id;
        current.sendResponse(0, result);
    }
}
const endpoint: tars.EndpointF = new tars.EndpointF();
const user: js.User_t = new js.User_t();
user.name = endpoint.host;
''')
    run(work, prefix / 'node_modules/.bin/tsc', '--strict', '--skipLibCheck', '--target', 'es2020',
        '--module', 'commonjs', 'use.ts', 'ts/NodeTarsProxy.ts', 'ts/NodeTarsImp.ts')
    endpoint = port()
    config = (sample / 'TARS.NodeTarsServer.config.conf').read_text()
    config = re.sub(r'(?m)^\s*(node|locator|stat|property|notify|log|config)=.*$', '', config)
    config = re.sub(r'path=/.*', 'path=.', config)
    (work / 'local.conf').write_text(config.replace('14002', str(endpoint)).replace('10002', str(port())))
    (work / 'server.js').write_text((sample / 'main.js').read_text().replace('../../../../protal.js','@tars/rpc').replace('process.env.TARS_CONFIG || "./TARS.NodeTarsServer.config.conf"', '"./local.conf"'))
    rpc(work, work, endpoint)
    if os.getenv('P7_MIXED') == '1':
        old = work / 'old'
        old.mkdir()
        for name in ['local.conf', 'server.js', 'NodeTarsImp.js', 'NodeTars.tars']:
            shutil.copy(work / name, old)
        reference = legacy_tool('LEGACY_TARS2NODE')
        for mode in ['--server', '--client']:
            for flags in [[], ['--ts', '--dir=ts']]:
                run(old, reference, '--with-tars', mode, *flags, 'NodeTars.tars', env=legacy_env())
        assert (old / 'NodeTarsImp.js').read_bytes() == (sample / 'NodeTarsImp.js').read_bytes()
        # The old generator reads e.message without narrowing catch variables.
        run(old, prefix / 'node_modules/.bin/tsc', '--strict', '--esModuleInterop', '--useUnknownInCatchVariables', 'false',
            '--skipLibCheck', '--target', 'es2020',
            '--module', 'commonjs', 'ts/NodeTarsProxy.ts', 'ts/NodeTarsImp.ts')
        for base in [old, work]:
            for name in ['local.conf', 'server.js', 'NodeTarsImp.js']:
                shutil.copy(base / name, base / 'ts')
        rpc(work, old, endpoint)
        rpc(work / 'ts', old, endpoint)
        print('Node old JS/TS clients -> new JS/TS servers passed', flush=True)
        rpc(old, work, endpoint)
        rpc(old / 'ts', work, endpoint)
        print('Node new JS/TS clients -> old JS/TS servers passed', flush=True)
    print('Web proxy, JS and TS RPC passed')


def rpc(service, caller, endpoint):
    with server(service, endpoint, 'node', 'server.js'):
        run(caller, 'node', '-e', """
const rpc = require('@tars/rpc'), assert = require('assert');
(async () => {
  for (const dir of ['./','./ts/']) {
    const api = require(dir+'NodeTarsProxy').tars;
    const connect = () => new rpc.Communicator().stringToProxy(api.NodeTarsProxy,'TARS.NodeTarsServer.NodeTarsObj@tcp -h 127.0.0.1 -p %d -t 3000');
    const p = connect();
    const req = new api.User_t().readFromObject({name:'测试'});
    const r = (await p.getall(req)).response;
    assert.equal(r.return,10000);
    assert.equal(r.arguments.stResult.iLevel,11000);
    const tup = connect();
    tup.setVersion(require('@tars/stream').Tup.TUP_SIMPLE);
    assert.equal((await tup.getUsrName(req.name)).response.arguments.sValue2,'OUT_测试_2');
  }
  process.exit(0);
})().catch(e => {console.error(e); process.exit(1)});
""" % endpoint)


if __name__ == '__main__':
    prefix = Path(os.environ['NODE_TEST_ROOT']).resolve()
    with tempfile.TemporaryDirectory(dir=prefix) as tmp:
        check(Path(tmp), prefix)
