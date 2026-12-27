import prx.Demo.Msg;
import prx.Demo.Keyed;

class Caller {
    public static void main(String[] args) {
        Msg a = new Msg(1, "text");
        Msg copy = (Msg) a.clone();
        if (copy == a || !a.equals(copy) || a.hashCode() != copy.hashCode()) throw new AssertionError();
        copy.text = "changed";
        if (a.equals(copy)) throw new AssertionError();
        Keyed x = new Keyed(7, "before");
        Keyed y = new Keyed(7, "after");
        if (!x.equals(y) || x.hashCode() != y.hashCode()) throw new AssertionError();
        y.id = 8;
        if (x.equals(y)) throw new AssertionError();
    }
}
