import com.qq.tars.protocol.tars.TarsInputStream;
import com.qq.tars.protocol.tars.TarsOutputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.Arrays;
import prx.Demo.*;

public final class AndroidCodec {
    public static void main(String[] args) throws Exception {
        prx.Config.Opts opts = new prx.Config.Opts();
        if (opts.count != 42 || !"good".equals(opts.title) || opts.mode != 1 ||
            new prx.Config.Extra().count != 42) throw new AssertionError("constant defaults");
        Msg msg = new Msg(-300, "你好");
        TarsOutputStream out = new TarsOutputStream();
        out.setServerEncoding(StandardCharsets.UTF_8);
        msg.writeTo(out);
        byte[] wire = out.toByteArray();
        Files.write(Paths.get("android.bin"), wire);
        TarsInputStream input = new TarsInputStream(wire);
        input.setServerEncoding(StandardCharsets.UTF_8);
        Msg copy = new Msg();
        copy.readFrom(input);
        if (copy.id != msg.id || !msg.text.equals(copy.text)) throw new AssertionError();

        Detail detail = new Detail(true, (short)-42, new byte[]{0, 1, -1}, State._Cold);
        out = new TarsOutputStream();
        detail.writeTo(out);
        Detail decoded = new Detail();
        if (decoded.status != State._Warm) throw new AssertionError();
        decoded.readFrom(new TarsInputStream(out.toByteArray()));
        if (!decoded.enabled || decoded.code != -42 || decoded.status != State._Cold ||
            !Arrays.equals(decoded.data, detail.data)) throw new AssertionError();
    }
}
