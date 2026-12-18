const assert = require('node:assert/strict');
const fs = require('node:fs');
const S = require('@tars/stream');
const {Item, Envelope, Packet} = require('./models/WireTars').Wire;
const read = (type, buf) => type.create(new S.TarsInputStream(new S.BinBuffer(buf)));
const encode = obj => obj.toBinBuffer().toNodeBuffer();
const item = new Item();
item.id = 42;
item.name = 'Tars';
assert.equal(encode(item).toString('hex'), '160454617273202a');
assert.throws(() => read(Item, Buffer.from('1600', 'hex')));
assert.equal(read(Item, Buffer.from('2007', 'hex')).name, '');
for (const full of [true, false]) {
    const path = full ? 'full' : 'empty';
    const packet = new Packet();
    packet.seq = full ? '9223372036854775807' : '-9223372036854775808';
    packet.item.id = full ? 42 : 7;
    if (full) {
        packet.item.name = '小林 🌏\n"';
        for (const tag of ['a','b','a']) packet.tags.push(tag);
        packet.attrs.set('one', '一');
        packet.attrs.set('two', '二');
    }
    if (process.argv[2] === 'write') {
        fs.writeFileSync(path + '.node.bin', encode(packet));
    } else {
        const decoded = read(Packet, fs.readFileSync(path + '.go.bin'));
        assert.deepEqual(decoded.toObject(), packet.toObject());
    }
}
for (const value of ['9223372036854775808', '-9223372036854775809', '1.5', '1e3', '0xff', '', ' 1', '+1', 2 ** 53, {}]) {
    const packet = new Packet();
    packet.seq = value;
    assert.throws(() => encode(packet), RangeError);
}

// A missing optional struct/list is materialized by this binding.
const absent = Buffer.from('0001', 'hex');
const envelope = read(Envelope, absent);
assert.equal(envelope.child.id, 0);
assert.deepEqual(envelope.labels.toObject(), []);
assert.notDeepEqual(encode(envelope), absent);
assert.deepEqual(read(Envelope, encode(envelope)).toObject(), envelope.toObject());
