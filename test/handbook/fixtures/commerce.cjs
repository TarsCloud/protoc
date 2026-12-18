const assert = require('node:assert/strict');
const fs = require('node:fs');
const S = require('@tars/stream');
const {Payments} = require('./sdk/' + process.argv[2] + '/PaymentServiceProxy');
assert.equal(typeof Payments.PaymentServiceProxy, 'function');
const values = JSON.parse(fs.readFileSync('values.json'));
for (const [i, value] of values.entries()) {
    const r = new Payments.Receipt();
    for (const initial of [r.purchase.buyer.buyerId, r.purchase.orderId, r.purchase.total.cents, r.paid.cents]) {
        assert.equal(typeof initial, 'string', 'long_type=string required for every model');
    }
    r.purchase.orderId = value;
    r.purchase.buyer.buyerId = values[(i + 1) % values.length];
    r.purchase.total.cents = values[(i + 2) % values.length];
    r.paid.cents = values[(i + 3) % values.length];
    r.purchase.total.currency = r.paid.currency = 'CNY';
    if (process.argv[3] === 'write') {
        fs.writeFileSync(i + '.js.bin', r.toBinBuffer().toNodeBuffer());
    } else {
        const data = fs.readFileSync(i + '.peer.bin');
        const decoded = Payments.Receipt.create(new S.TarsInputStream(new S.BinBuffer(data)));
        assert.deepEqual(decoded.toObject(), r.toObject());
    }
}
