using System;
using System.IO;
using Tup.Tars;

class Legacy
{
    static void Main()
    {
        if (new Config.Opts().mode != (int)Config.Mode.Busy ||
            new Config.Extra().size != (int)Config.Size.Large || Config.Const.LIMIT != 42 || Config.Const.OTHER != 7)
            throw new Exception("C# shared namespace");
        // Old List<byte> writers emitted LIST. Accept it and canonicalize to SIMPLE_LIST.
        var detail = new Demo.Detail();
        detail.ReadFrom(new TarsInputStream(new byte[] { 0x0c, 0x1c, 0x29, 0, 3, 0x0c, 0, 0x80, 0, 0xff }));
        var canonical = new TarsOutputStream();
        detail.WriteTo(canonical);
        if (BitConverter.ToString(canonical.toByteArray()) != "0C-1C-2D-00-00-03-00-80-FF")
            throw new Exception("Tup.Tars byte list or optional enum default");
        var input = new TarsInputStream(File.ReadAllBytes("cs.bin"));
        if (input.Read(0, 0, true) != -300 || input.Read("", 1, true) != "你好")
            throw new Exception("Tup.Tars decode");
        var output = new TarsOutputStream();
        output.Write(-300, 0);
        output.Write("你好", 1);
        File.WriteAllBytes("tup.bin", output.toByteArray());
        var msg = new Demo.Msg();
        msg.ReadFrom(new TarsInputStream(File.ReadAllBytes("c.bin")));
        if (msg.id != -300 || msg.text != "你好" || new Demo.Detail().status != (int)Demo.State.Warm)
            throw new Exception("C# compatibility codec");
        var encoded = new TarsOutputStream();
        msg.WriteTo(encoded);
        File.WriteAllBytes("tup-model.bin", encoded.toByteArray());
    }
}
