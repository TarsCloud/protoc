using System;
using System.Collections.Generic;
using System.Linq;
using System.Text;
using Tup.Tars;
using Conformance;

class CodecProbe {
    static byte[] Bytes(string s) {
        return Enumerable.Range(0, s.Length / 2).Select(i => Convert.ToByte(s.Substring(i*2,2),16)).ToArray();
    }
    static byte[] Native(string s) {
        var data = Bytes(s);
        if (BitConverter.IsLittleEndian) Array.Reverse(data);
        return data;
    }
    static void Main(string[] args) {
        var type = typeof(I32).Assembly.GetType("Conformance." + args[0], true);
        var want = (TarsStruct)Activator.CreateInstance(type);
        var v = args[1];
        int start = 2;
        if (want is OptionalDefaults opt) {
            start = 4;
            if (v != "-") opt.priority = int.Parse(v);
            if (args[2] != "-") opt.count = int.Parse(args[2]);
            if (args[3] != "-") opt.label = Encoding.UTF8.GetString(Bytes(args[3]));
        } else {
            var field = type.GetProperty("data");
            object value;
            switch (args[0]) {
                case "Binary": value = new List<byte>(Bytes(v)); break;
                case "Text": case "Text1": value = Encoding.UTF8.GetString(Bytes(v)); break;
                case "F32": value = BitConverter.ToSingle(Native(v),0); break;
                case "F64": value = BitConverter.ToDouble(Native(v),0); break;
                default: value = Convert.ChangeType(v, field.PropertyType); break;
            }
            field.SetValue(want, value);
        }
        var got = args.Length == start ? want : (TarsStruct)Activator.CreateInstance(type);
        for (int i = start; i < args.Length; i++)
            got.ReadFrom(new TarsInputStream(Bytes(args[i])));
        foreach (var field in type.GetProperties()) {
            var expected = field.GetValue(want);
            var actual = field.GetValue(got);
            if (expected is List<byte> bytes && actual is List<byte> copy && bytes.SequenceEqual(copy)) continue;
            if (!Equals(expected,actual)) throw new Exception(field.Name + ": expected " + expected + " got " + actual);
        }
        var output = new TarsOutputStream();
        got.WriteTo(output);
        Console.Write(BitConverter.ToString(output.toByteArray()).Replace("-","").ToLowerInvariant());
    }
}
