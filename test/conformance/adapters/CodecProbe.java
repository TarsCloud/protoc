package conformance;

import com.qq.tars.protocol.tars.TarsInputStream;
import com.qq.tars.protocol.tars.TarsOutputStream;
import com.qq.tars.protocol.tars.TarsStructBase;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.HexFormat;

public final class CodecProbe {
    private static final HexFormat HEX = HexFormat.of();

    private static String text(String value) {
        return new String(HEX.parseHex(value), StandardCharsets.UTF_8);
    }

    private static OptionalDefaults optional(String[] args) {
        var x = new OptionalDefaults();
        if (!args[1].equals("-")) x.priority = Integer.parseInt(args[1]);
        if (!args[2].equals("-")) x.count = Integer.parseInt(args[2]);
        if (!args[3].equals("-")) x.label = text(args[3]);
        return x;
    }

    private static TarsStructBase expected(String[] args) {
        String v = args[1];
        return switch (args[0]) {
            case "I32" -> new I32(Integer.parseInt(v));
            case "Tag14" -> new Tag14(Integer.parseInt(v));
            case "Tag15" -> new Tag15(Integer.parseInt(v));
            case "Tag255" -> new Tag255(Integer.parseInt(v));
            case "I64" -> new I64(Long.parseLong(v));
            case "U8" -> new U8(Short.parseShort(v));
            case "U16" -> new U16(Integer.parseInt(v));
            case "U32" -> new U32(Long.parseLong(v));
            case "Boolean" -> new Boolean(java.lang.Boolean.parseBoolean(v));
            case "F32" -> new F32(Float.intBitsToFloat(Integer.parseUnsignedInt(v, 16)));
            case "F64" -> new F64(Double.longBitsToDouble(Long.parseUnsignedLong(v, 16)));
            case "Text" -> new Text(text(v));
            case "Text1" -> new Text1(text(v));
            case "Binary" -> new Binary(HEX.parseHex(v));
            case "OptionalDefaults" -> optional(args);
            default -> throw new IllegalArgumentException(args[0]);
        };
    }

    private static boolean same(TarsStructBase a, TarsStructBase b) {
        if (a instanceof Binary x) return Arrays.equals(x.data, ((Binary)b).data);
        if (a instanceof F32 x)
            return Float.floatToRawIntBits(x.data) == Float.floatToRawIntBits(((F32)b).data);
        if (a instanceof F64 x)
            return Double.doubleToRawLongBits(x.data) == Double.doubleToRawLongBits(((F64)b).data);
        return a.equals(b);
    }

    public static void main(String[] args) {
        var want = expected(args);
        int start = want instanceof OptionalDefaults ? 4 : 2;
        var got = start == args.length ? want : want.newInit();
        for (int i = start; i < args.length; i++) {
            var input = new TarsInputStream(HEX.parseHex(args[i]));
            input.setServerEncoding(StandardCharsets.UTF_8);
            got.readFrom(input);
        }
        if (!same(want, got)) throw new AssertionError("expected " + want + " got " + got);
        var output = new TarsOutputStream();
        output.setServerEncoding(StandardCharsets.UTF_8);
        got.writeTo(output);
        System.out.print(HEX.formatHex(output.toByteArray()));
    }
}
