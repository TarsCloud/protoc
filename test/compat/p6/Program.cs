using System;
using System.IO;
using System.Threading.Tasks;
using Demo;

sealed class Service : EchoServant
{
    public override int echo(Msg req, out string reply)
    {
        reply = req.Text + "!";
        return req.Id;
    }
}

class Program
{
    static void Main()
    {
        var detail = new Detail { Code = -300, Data = new byte[] { 0, 255 } };
        var encoded = new TarsOutputStream();
        detail.WriteTo(encoded);
        var decoded = new Detail();
        decoded.ReadFrom(new TarsInputStream(encoded.ToByteArray()));
        if (decoded.Enabled || decoded.Code != -300 || decoded.Data[1] != 255 || decoded.Status != State.Warm)
            throw new Exception("boolean, short, bytes or enum");
        var service = new Service();
        var proxy = new EchoPrx();
        proxy.SetInvokeFunc(service.Dispatch);
        proxy.SetInvokeAsyncFunc((op, data) => Task.FromResult(service.Dispatch(op, data)));
        foreach (var id in new[] { 0, 127, -128, 128, -32768, 32768, -300 })
        {
            var req = new Msg { Id = id, Text = "你好" };
            var os = new TarsOutputStream();
            req.WriteTo(os);
            var bytes = os.ToByteArray();
            var copy = new Msg();
            copy.ReadFrom(new TarsInputStream(bytes));
            if (copy.Id != id || copy.Text != req.Text) throw new Exception("round trip " + id);
            if (proxy.echo(req, out string reply) != id || reply != "你好!")
                throw new Exception("dispatch " + id);
            if (proxy.echoAsync(req).GetAwaiter().GetResult() != id)
                throw new Exception("async dispatch " + id);
            if (id == -300) File.WriteAllBytes("cs.bin", bytes);
        }
        Console.WriteLine("C# codec and local dispatch passed");
    }
}
