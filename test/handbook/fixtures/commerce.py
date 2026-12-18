import json
from pathlib import Path

from Payments.PaymentTypes import Receipt

values = list(map(int, json.loads(Path("values.json").read_text())))
for i in range(len(values)):
    receipt = Receipt()
    receipt.fromBuffer(Path(f"{i}.js.bin").read_bytes())
    actual = [receipt.purchase.orderId, receipt.purchase.buyer.buyerId,
              receipt.purchase.total.cents, receipt.paid.cents]
    if actual != (values + values)[i:i + 4]:
        raise ValueError(f"Unexpected receipt {actual}")
    Path(f"{i}.peer.bin").write_bytes(receipt.toBuffer())
