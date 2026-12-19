import java.nio.file.*;
import java.util.*;
import relgate.Engine;

class Conformance {
    static void policyAndBatch() {
        String source = "prepare doc:d v 100\npermit p read doc when rel v and context.mfa == true";
        var cache = new Engine.PolicyCache(2);
        var first = cache.getOrCompile(source);
        var second = cache.getOrCompile(source + " ");
        if (first == second || cache.getOrCompile(new String(source)) != first)
            throw new AssertionError("cache key");
        try { cache.getOrCompile("broken"); throw new AssertionError(); }
        catch (IllegalArgumentException expected) { }
        if (cache.getOrCompile(source + " ") != second || cache.getOrCompile(source) != first)
            throw new AssertionError("failed compilation changed cache");
        cache.getOrCompile("permit other read doc");
        if (cache.getOrCompile(source) != first || cache.getOrCompile(source + " ") == second)
            throw new AssertionError("LRU eviction");
        var bypass = new Engine.PolicyCache(0);
        if (bypass.getOrCompile(source) == bypass.getOrCompile(source)) throw new AssertionError();
        try { new Engine.PolicyCache(-1); throw new AssertionError(); }
        catch (IllegalArgumentException expected) { }

        var left = first.bind("user:a v doc:d");
        try { first.bind("user:a v doc:d\nbad"); throw new AssertionError(); }
        catch (IllegalArgumentException expected) { }
        var right = first.bind("user:b v doc:d");
        var attrs = new HashMap<>(Map.of("context.mfa","true"));
        var a = new Engine.Request("user:a","read","doc:d",attrs);
        var b = new Engine.Request("user:b","read","doc:d",attrs);
        attrs.clear();
        var invalid = new Engine.Request("bad","read","doc:d",Map.of());
        var missing = new Engine.Request("user:a","read","doc:d",Map.of());
        var batch = List.of(a,invalid,b,missing,a);
        var results = left.evaluateBatch(batch);
        if (!results.equals(batch.stream().map(left::evaluate).toList()) ||
            !results.get(0).allowed() || !"invalid request".equals(results.get(1).error()) ||
            results.get(2).allowed() || results.get(2).error() != null ||
            !"missing attribute".equals(results.get(3).error()) || !results.get(4).allowed() ||
            right.evaluate(a).allowed() || !right.evaluate(b).allowed() ||
            !right.evaluateBatch(List.of()).isEmpty()) throw new AssertionError(results);

        // Bulk binding preserves duplicate edges and their budget costs.
        var limited = Engine.Policy.compile("limit 4\npermit p read doc when rel v");
        String edges = "user:b v doc:d\nuser:a v doc:d";
        if (!limited.bind(edges).evaluate(a).allowed() ||
            !"evaluation limit".equals(limited.bind("user:b v doc:d\n" + edges).evaluate(a).error()))
            throw new AssertionError("tuple load order or duplicates");

        java.util.stream.IntStream.range(0,64).parallel().forEach(i -> {
            var policy = cache.getOrCompile(source);
            var engine = policy.bind(i % 2 == 0 ? "user:a v doc:d" : "user:b v doc:d");
            if (policy != first || engine.evaluate(a).allowed() != (i % 2 == 0))
                throw new AssertionError("concurrent binding");
        });
    }

    static void blockUpdates() throws Exception {
        var source = Files.readString(Path.of("examples/documents.rg"));
        var graph = Files.readString(Path.of("examples/documents.tuples"));
        String membership = "User:1042 member Group:research";
        var compiled = new Engine.PolicyCache(1).getOrCompile(source);
        var original = compiled.bind(graph);
        var store = new Engine.Store(original);
        var read = new Engine.Request("User:1042", "read", "Document:plan", Map.of());
        var folder = new Engine.Request("User:1042", "read", "Folder:reports", Map.of());
        var requests = List.of(read, folder);
        store.update(membership, "");
        var fresh = compiled.bind(graph.replace(membership, ""));
        if (!original.evaluateBatch(requests).stream().allMatch(d -> d.allowed()) ||
            store.snapshot().evaluateBatch(requests).stream().anyMatch(d -> d.allowed()) ||
            !store.snapshot().evaluateBatch(requests).equals(fresh.evaluateBatch(requests)))
            throw new AssertionError("block snapshot revocation");
        try {
            store.update("", "User:1042 read Document:plan");
            throw new AssertionError("writable permission");
        } catch (IllegalArgumentException expected) { }
        if (store.snapshot().evaluate(read).allowed()) throw new AssertionError("failed update");
    }

    static void preparedUpdates() throws Exception {
        var updates = Files.readAllLines(Path.of("tests/updates.txt"));
        for (int cap : List.of(1,100)) for (int limit : List.of(4,100)) {
            String policy = "limit " + limit + "\nderive doc v member from parent\npermit p read doc when rel v";
            String indexed = "prepare doc:a v " + cap + "\nprepare doc:b v " + cap + "\n" + policy;
            var store = new Engine.Store(Engine.compile(indexed,""));
            var tuples = new LinkedHashSet<String>();
            for (String line : updates) {
                String[] pair = line.split("[|]", -1);
                tuples.remove(pair[0]);
                if (!pair[1].isEmpty()) tuples.add(pair[1]);
                store.update(pair[0],pair[1]);
                var fresh = Engine.compile(policy,String.join("\n",tuples));
                for (String doc : List.of("doc:a","doc:b")) for (String user : List.of("user:a","user:b","user:c")) {
                    var actual = store.snapshot().check(user,"read",doc,Map.of());
                    if (!actual.equals(fresh.check(user,"read",doc,Map.of())))
                        throw new AssertionError(line + " " + doc + " " + user);
                }
            }
        }
    }

    static String run(String[] w) {
        Engine e;
        try {
            e = w[0].startsWith("json:") ? Engine.compileJson(w[0].substring(5))
                : Engine.compile(w[0].replace('~','|').replace(';','\n'), w[1].replace(';','\n'));
        } catch (IllegalArgumentException ex) {
            return "reject|||" + ex.getMessage();
        }
        String[] q = w[2].split(" ");
        Map<String,String> attrs = new HashMap<>();
        if (!w[3].isEmpty()) for (String pair : w[3].split(" ")) {
            String[] kv = pair.split("=", 2);
            attrs.put(kv[0], kv[1]);
        }
        var d = e.check(q[0], q[1], q[2], attrs);
        if (!d.equals(e.explain(q[0], q[1], q[2], attrs).decision()))
            throw new AssertionError("Check and explanation disagree for " + w[2]);
        var request = new Engine.Request(q[0],q[1],q[2],attrs);
        if (!d.equals(e.evaluate(request)) || !List.of(d,d).equals(e.evaluateBatch(List.of(request,request))))
            throw new AssertionError("Check and batch disagree for " + w[2]);
        return String.join("|", d.allowed() ? "allow" : "deny",
            String.join(",", d.permits()), String.join(",", d.forbids()), Objects.toString(d.error(), ""));
    }

    public static void main(String[] args) throws Exception {
        policyAndBatch();
        preparedUpdates();
        blockUpdates();
        int count = 0;
        Engine old = Engine.compile("prepare doc:d v 100\npermit p read doc when rel v","user:a v doc:d");
        Engine.Store store = new Engine.Store(old);
        try { store.update("user:a v doc:d","bad"); throw new AssertionError(); }
        catch (IllegalArgumentException expected) { if (store.snapshot() != old) throw new AssertionError(); }
        store.update("user:a v doc:d","user:b v doc:d");
        var trace = store.snapshot().explain("user:b","read","doc:d", Map.of());
        if (!trace.decision().allowed() || !trace.rules().get(0).conditions().equals(List.of(true)) ||
            !old.check("user:a","read","doc:d",Map.of()).allowed() ||
            store.snapshot().check("user:a","read","doc:d",Map.of()).allowed()) throw new AssertionError();
        for (String line : Files.readAllLines(Path.of(System.getenv().getOrDefault("RELGATE_CASES","tests/cases.txt")))) {
            if (line.startsWith("//")) continue;
            String[] w = line.split("[|]", 5);
            String got = run(w);
            if (!w[4].equals(got)) throw new AssertionError(line + " got " + got);
            count++;
        }
        for (String line : Files.readAllLines(Path.of("tests/invalid-blocks.txt"))) {
            try { Engine.compile(line, ""); }
            catch (IllegalArgumentException expected) { continue; }
            throw new AssertionError("accepted " + line);
        }
        for (String line : Files.readAllLines(Path.of("tests/invalid-json.txt"))) {
            try { Engine.compileJson(line); }
            catch (IllegalArgumentException expected) { count++; continue; }
            throw new AssertionError("accepted " + line);
        }
        var typed = Engine.compileJson(Files.readString(Path.of("examples/typed-v2.json")));
        var attrs = Map.of("principal.tenant","a","resource.tenant","a","context.mfa","false","context.level","5");
        if (!typed.check("user:1042","read","doc:plan",attrs).allowed() ||
            typed.check("user:2087","read","doc:plan",attrs).allowed()) throw new AssertionError("typed snapshot");
        System.out.println(count + " cases passed");
    }
}
