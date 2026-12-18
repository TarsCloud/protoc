import com.qq.tars.protocol.tars.TarsInputStream
import com.qq.tars.protocol.tars.TarsOutputStream

fun main() {
    Class.forName("wide.WideServicePrx")
    Class.forName("wide.WideServicePrxProxy")
    check(wide.Fits().copy(p0 = 1L).p0 == 1L)
    val obj = wide.Large()
    obj.p0 = Long.MIN_VALUE
    obj.p127 = Long.MAX_VALUE
    val output = TarsOutputStream()
    obj.writeTo(output)
    val copy = wide.Large()
    copy.readFrom(TarsInputStream(output.toByteArray()))
    check(copy == obj && copy.p0 == Long.MIN_VALUE && copy.p127 == Long.MAX_VALUE)
}
