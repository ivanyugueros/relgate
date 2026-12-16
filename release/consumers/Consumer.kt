import java.io.File
import relgate.Engine

fun main() {
    val engine = Engine.compileJson(File("docs.json").readText())
    val attrs = mapOf("principal.tenant" to "x", "resource.tenant" to "x", "context.mfa" to "true")
    val ds = engine.evaluateBatch(listOf("user:1042", "user:2087").map {
        Engine.Request(it, "read", "doc:plan", attrs)
    })
    check(ds.size == 2 && ds[0].allowed() && ds[0].error() == null)
    check(!ds[1].allowed() && ds[1].error() == null && ds[1].forbids() == listOf("blocked"))
}
