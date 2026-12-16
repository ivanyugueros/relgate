import relgate.Engine
import java.io.File

fun main() {
    val engine = Engine.compile(
        File("examples/docs.rg").readText(),
        File("examples/docs.tuples").readText()
    )
    val snapshot = Engine.compileJson(File("examples/docs.json").readText())
    val attrs = mapOf("context.mfa" to "true", "principal.tenant" to "acme", "resource.tenant" to "acme")

    fun read(user: String): Engine.Decision {
        val decision = engine.check(user, "read", "doc:plan", attrs)
        check(decision == snapshot.check(user, "read", "doc:plan", attrs))
        println(decision)
        return decision
    }

    check(read("user:1042").allowed())
    val blocked = read("user:2087")
    check(!blocked.allowed() && blocked.forbids() == listOf("blocked") && blocked.permits() == listOf("read_docs"))
}
