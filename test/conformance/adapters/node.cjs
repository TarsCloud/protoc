'use strict';
const assert = require('node:assert/strict');
const S = require('@tars/stream');
const [name, ...args] = process.argv.slice(2);
const optional = name === 'OptionalDefaults';
const Type = (optional ? require('./optionalTars.js') : require('./fieldsTars.js')).Conformance[name];
const want = new Type();
const bytes = s => Buffer.from(s, 'hex');
if (optional) {
    if (args[0] !== '-') want.priority = Number(args[0]);
    if (args[1] !== '-') want.count = Number(args[1]);
    if (args[2] !== '-') want.label = bytes(args[2]).toString('utf8');
} else {
    const v = args[0];
    switch (name) {
        case 'I64': want.data = v; break;
        case 'Boolean': want.data = v === 'true'; break;
        case 'F32': want.data = bytes(v).readFloatBE(); break;
        case 'F64': want.data = bytes(v).readDoubleBE(); break;
        case 'Text':
        case 'Text1': want.data = bytes(v).toString('utf8'); break;
        case 'Binary': want.data = new S.BinBuffer(bytes(v)); break;
        default: want.data = Number(v);
    }
}
let got = want;
for (const wire of args.slice(optional ? 3 : 1)) {
    got = Type.create(new S.TarsInputStream(new S.BinBuffer(bytes(wire))));
}
if (name === 'Binary') {
    assert.deepEqual(got.data.toNodeBuffer(), want.data.toNodeBuffer());
} else {
    assert.deepEqual(got.toObject(), want.toObject());
}
process.stdout.write(got.toBinBuffer().toNodeBuffer().toString('hex'));
