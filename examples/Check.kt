import relgate.Engine
import java.io.File

fun main() {
    val engine = Engine.compile(File("examples/docs.rg").readText(),
                                File("examples/docs.tuples").readText())
    val decision = engine.check("user:alice", "read", "doc:plan",
        mapOf("context.mfa" to "true", "principal.tenant" to "acme", "resource.tenant" to "acme"))
    check(decision.allowed())
    println(decision)
    val bob = engine.check("user:bob", "read", "doc:plan",
        mapOf("context.mfa" to "true", "principal.tenant" to "acme", "resource.tenant" to "acme"))
    check(!bob.allowed() && bob.forbids() == listOf("blocked") && bob.permits() == listOf("read_docs"))
    println(bob)
}
