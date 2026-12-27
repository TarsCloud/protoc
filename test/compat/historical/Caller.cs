// Minimal SDK signatures for both generations of the TUP API.
#if TUP_SDK
namespace Tup.Tars {
#else
namespace Wup.Tars {
#endif
    public abstract class TarsStruct {
        public abstract void WriteTo(TarsOutputStream s);
        public abstract void ReadFrom(TarsInputStream s);
        public abstract void Display(System.Text.StringBuilder b, int level);
    }
    public class TarsOutputStream { public void Write(object o, int tag) {} }
    public class TarsInputStream { public object Read(object o, int tag, bool required) => o; }
    public class TarsDisplayer {
        public TarsDisplayer(System.Text.StringBuilder b, int level) {}
        public void Display(object value, string key) {}
    }
}
class Caller {
    static void Main() {
        var b = new Split.B { a = new Split.A { state = (int)Split.Alpha.First } };
        if (b.a.state != Split.Const.CodeA || Split.Const.CodeB != 9 || (int)Split.Beta.Bad != 1)
            throw new System.Exception("missing split declarations");
    }
}
