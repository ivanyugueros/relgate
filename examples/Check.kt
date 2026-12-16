import relgate.Engine
import java.io.File

fun main() {
    checkModels()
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

// A lead inherits reviewer approval. Removing that assignment must preserve
// the separate writer role used together with viewer access and MFA.
private fun checkModels() {
    val policy = "prepare doc:plan approver 100\n" + File("examples/models.rg").readText()
    val store = Engine.Store(Engine.compile(policy, File("examples/models.tuples").readText()))
    val before = store.snapshot()
    val mfa = mapOf("context.mfa" to "true")
    check(before.check("user:1042", "approve", "doc:plan", emptyMap()).allowed())
    store.update("user:1042 member role:lead", "")
    val after = store.snapshot()
    check(!after.check("user:1042", "approve", "doc:plan", emptyMap()).allowed())
    check(after.check("user:1042", "publish", "doc:plan", mfa).allowed())
    check(!after.check("user:1042", "publish", "doc:plan", emptyMap()).allowed())
    check(!after.check("user:2087", "publish", "doc:plan", mfa).allowed())
}
