const assert = require("assert").strict;
const S = require("@tars/stream");
for (const dir of ["regular","small","raw"]) {
    const raw = dir === "raw";
    const {JsonTest:J} = require("./"+dir+"/Json");
    const server = new J.EchoImp();
    let called = false;
    server.echo = (current, req, reply) => {
        called = true;
        assert(req instanceof J.Request);
        assert(req.item instanceof J.Entry);
        assert.equal(req.item.id, 9007199254740993n);
        assert.deepEqual(req.item.name, raw ? Buffer.from("unknown") : "unknown");
        assert.equal(req.enabled, false);
        assert.deepEqual(reply, raw ? Buffer.from("out") : "out");
        assert(req.rows.at(0) instanceof J.Entry);
        assert.equal(req.rows.at(0).id, 3n);
        assert.equal(req.groups.get("k").at(0), 9n);
        assert.deepEqual(req.data.toNodeBuffer(), Buffer.from([1,2]));
        if (dir === "regular") assert.equal(req.toObject().item.name, "unknown");
        current.sendResponse(42, "ok");
    };
    const input = {req:{item:{id:"9007199254740993"}, rows:[{id:3}], groups:{k:["9"]},
        enabled:false, data:[1,2]},reply:"out"};
    const unsafe = JSON.stringify(input).replace('"9007199254740993"', '9007199254740993');
    assert.throws(() => server.onDispatch({getRequestVersion:()=>S.Tup.JSON_VERSION},
        "echo", new S.BinBuffer(Buffer.from(unsafe))), /decimal strings/);
    assert(!called);
    let output;
    server.onDispatch({getRequestVersion:()=>S.Tup.JSON_VERSION,
        doResponse:b=>{output=JSON.parse(b.toNodeBuffer().toString());}},
        "echo",new S.BinBuffer(Buffer.from(JSON.stringify(input))));
    assert(called);
    assert.deepEqual(output,{tars_ret:42,reply:"ok"});
    server.rows = (current, req) => current.sendResponse(req.rows);
    server.onDispatch({getRequestVersion:()=>S.Tup.JSON_VERSION,
        doResponse:b=>{output=JSON.parse(b.toNodeBuffer().toString());}},
        "rows",new S.BinBuffer(Buffer.from(JSON.stringify(input))));
    assert.deepEqual(output, {tars_ret:[{id:"3", name:raw ? Buffer.from("unknown").toJSON() : "unknown"}]});
}
