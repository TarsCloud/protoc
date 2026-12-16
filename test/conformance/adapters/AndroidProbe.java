package prx.Conformance;

import com.qq.tars.protocol.tars.TarsInputStream;
import com.qq.tars.protocol.tars.TarsOutputStream;
import com.qq.tars.protocol.tars.TarsStructBase;
import java.nio.charset.StandardCharsets;
import com.qq.tars.common.util.HexUtil;
import java.util.Locale;
import java.lang.reflect.Field;
import java.math.BigInteger;
import java.util.Objects;

public final class AndroidProbe {
    private static String text(String value) {
        return new String(HexUtil.hexStr2Bytes(value), StandardCharsets.UTF_8);
    }

    public static void main(String[] args) throws Exception {
        Class<? extends TarsStructBase> type = Class.forName("prx.Conformance." + args[0]).asSubclass(TarsStructBase.class);
        TarsStructBase want = type.getConstructor().newInstance();
        int start = 2;
        String v = args[1];
        if (want instanceof OptionalDefaults) {
            OptionalDefaults x = (OptionalDefaults) want;
            start = 4;
            if (!v.equals("-")) x.priority = Integer.parseInt(v);
            if (!args[2].equals("-")) x.count = Integer.parseInt(args[2]);
            if (!args[3].equals("-")) x.label = text(args[3]);
        } else {
            Object value;
            switch (args[0]) {
                case "I64": case "U32": value = Long.valueOf(v); break;
                case "U8": value = Short.valueOf(v); break;
                case "Boolean": value = java.lang.Boolean.valueOf(v); break;
                case "F32": value = Float.intBitsToFloat(new BigInteger(v, 16).intValue()); break;
                case "F64": value = Double.longBitsToDouble(new BigInteger(v, 16).longValue()); break;
                case "Text": case "Text1": value = text(v); break;
                case "Binary": value = HexUtil.hexStr2Bytes(v); break;
                default: value = Integer.valueOf(v);
            }
            type.getField("data").set(want, value);
        }
        TarsStructBase got = start == args.length ? want : type.getConstructor().newInstance();
        for (int i = start; i < args.length; i++) {
            TarsInputStream input = new TarsInputStream(HexUtil.hexStr2Bytes(args[i]));
            input.setServerEncoding(StandardCharsets.UTF_8);
            got.readFrom(input);
        }
        for (Field field : type.getDeclaredFields()) {
            if (java.lang.reflect.Modifier.isStatic(field.getModifiers())) continue;
            if (!Objects.deepEquals(field.get(want), field.get(got)))
                throw new AssertionError(field.getName() + " differs");
        }
        TarsOutputStream output = new TarsOutputStream();
        output.setServerEncoding(StandardCharsets.UTF_8);
        got.writeTo(output);
        System.out.print(HexUtil.bytes2HexStr(output.toByteArray()).toLowerCase(Locale.ROOT));
    }
}
