import com.qq.tars.protocol.tars.TarsInputStream
import demo.Msg
import demo.EchoPrxProxy
import com.qq.tars.common.support.Holder

// Compile all overloads against the implementation, not just the interface.
fun namedCalls(proxy: EchoPrxProxy, msg: Msg, reply: Holder<String>) {
    proxy.echo(reply = reply, req = msg)
    proxy.echo(req = msg, ctx = null, reply = reply)
    proxy.async_echo(req = msg, callback = null)
    proxy.async_echo(ctx = null, callback = null, req = msg)
    proxy.promise_echo(reply = reply, req = msg)
    proxy.promise_echo(req = msg, ctx = null, reply = reply)
}

fun main() {
    val msg = Msg(id = 42)
    val payload = byteArrayOf(0, 42)
    check(msg.toByteArray().contentEquals(payload))
    msg.text = "before"
    msg.readFrom(TarsInputStream(payload))
    check(msg == Msg(42, ""))
}
