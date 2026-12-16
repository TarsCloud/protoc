package conformance

import com.qq.tars.protocol.tars.TarsInputStream
import com.qq.tars.protocol.tars.TarsOutputStream
import java.util.HexFormat

private val hex = HexFormat.of()

fun main(args: Array<String>) {
    val v = args[1]
    val want = when (args[0]) {
        "I32" -> I32(v.toInt())
        "Tag14" -> Tag14(v.toInt())
        "Tag15" -> Tag15(v.toInt())
        "Tag255" -> Tag255(v.toInt())
        "I64" -> I64(v.toLong())
        "U8" -> U8(v.toShort())
        "U16" -> U16(v.toInt())
        "U32" -> U32(v.toLong())
        "Boolean" -> Boolean(v.toBooleanStrict())
        "F32" -> F32(Float.fromBits(v.toUInt(16).toInt()))
        "F64" -> F64(Double.fromBits(v.toULong(16).toLong()))
        "Text" -> Text(hex.parseHex(v).decodeToString())
        "Text1" -> Text1(hex.parseHex(v).decodeToString())
        "Binary" -> Binary(hex.parseHex(v))
        "OptionalDefaults" -> OptionalDefaults().apply {
            if (v != "-") priority = v.toInt()
            if (args[2] != "-") count = args[2].toInt()
            if (args[3] != "-") label = hex.parseHex(args[3]).decodeToString()
        }
        else -> error("Unknown binding ${args[0]}")
    }
    val wires = args.drop(if (want is OptionalDefaults) 4 else 2)
    val got = if (wires.isEmpty()) want else want.newInit()
    for (wire in wires) {
        val input = TarsInputStream(hex.parseHex(wire))
        input.setServerEncoding(Charsets.UTF_8)
        got.readFrom(input)
    }
    val same = when (want) {
        is Binary -> want.data.contentEquals((got as Binary).data)
        is F32 -> want.data.toRawBits() == (got as F32).data.toRawBits()
        is F64 -> want.data.toRawBits() == (got as F64).data.toRawBits()
        else -> want == got
    }
    check(same) { "Expected $want got $got" }
    val out = TarsOutputStream()
    out.setServerEncoding(Charsets.UTF_8)
    got.writeTo(out)
    print(hex.formatHex(out.toByteArray()))
}
