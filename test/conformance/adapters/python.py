"""Exercise the generated Python classes, including repeated fromBuffer calls."""
import struct
import sys

sys.path.insert(0, sys.argv[1])
from Conformance import fields, optional


def scalar(name, value):
    if name == "Boolean":
        return value == "true"
    if name in ("Text", "Text1"):
        return bytes.fromhex(value).decode("utf-8")
    if name == "Binary":
        return bytes.fromhex(value)
    if name in ("F32", "F64"):
        return struct.unpack(">f" if name == "F32" else ">d", bytes.fromhex(value))[0]
    return int(value)


def main(name, *args):
    if name == "OptionalDefaults":
        cls = optional.OptionalDefaults
        want = cls()
        for field, raw in zip(("priority", "count", "label"), args[:3]):
            if raw != "-":
                setattr(want, field, scalar("Text" if field == "label" else "I32", raw))
        wires = args[3:]
    else:
        cls = getattr(fields, name)
        want = cls()
        want.data = scalar(name, args[0])
        wires = args[1:]
    got = cls() if wires else want
    for wire in wires:
        got.fromBuffer(bytes.fromhex(wire))
    for key, *_ in cls._fields:
        actual, expected = getattr(got, key), getattr(want, key)
        if type(actual) is not type(expected) or actual != expected:
            raise ValueError(f"{key}: expected {expected!r}, got {actual!r}")
    sys.stdout.write(got.toBuffer().hex())


if __name__ == "__main__":
    main(*sys.argv[2:])
