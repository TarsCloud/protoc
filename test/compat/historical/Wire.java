import com.qq.tars.protocol.tars.TarsInputStream;
import com.qq.tars.protocol.tars.TarsStructBase;
import java.util.HexFormat;

class Wire {
    static void expect(TarsStructBase value, String expected) {
        String actual = HexFormat.of().formatHex(value.toByteArray());
        if (!expected.equals(actual)) throw new AssertionError(actual + " expected " + expected);
    }

    public static void main(String[] args) {
        boolean compact = Boolean.parseBoolean(args[0]);
        String expected = compact ? "002a" : "002a1600";
        demo.Msg javaMsg = new demo.Msg();
        prx.Demo.Msg androidMsg = new prx.Demo.Msg();
        javaMsg.id = androidMsg.id = 42;
        expect(javaMsg, expected);
        expect(androidMsg, expected);
        javaMsg.text = androidMsg.text = null;
        expect(javaMsg, "002a");
        expect(androidMsg, "002a");
        for (String wire : new String[]{"002a", "002a1600"}) {
            javaMsg.text = androidMsg.text = "before";
            byte[] bytes = HexFormat.of().parseHex(wire);
            javaMsg.readFrom(new TarsInputStream(bytes));
            androidMsg.readFrom(new TarsInputStream(bytes));
            if (!"".equals(javaMsg.text) || !"".equals(androidMsg.text)) throw new AssertionError("stale text");
        }
        demo.Detail detail = new demo.Detail();
        prx.Demo.Detail mobile = new prx.Demo.Detail();
        detail.data = mobile.data = new byte[0];
        String prefix = "0c1c2d000c";
        expect(detail, compact ? prefix : prefix + "3001");
        expect(mobile, compact ? prefix : prefix + "3001");
        detail.status = mobile.status = 0;
        expect(detail, prefix + "3c");
        expect(mobile, prefix + "3c");
    }
}
