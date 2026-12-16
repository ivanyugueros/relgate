import java.nio.file.*;
import java.util.*;
import relgate.Engine;

class Conformance {
    static String run(String[] w) {
        Engine e;
        try {
            e = Engine.compile(w[0].replace(';','\n'), w[1].replace(';','\n'));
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
        return String.join("|", d.allowed() ? "allow" : "deny",
            String.join(",", d.permits()), String.join(",", d.forbids()), Objects.toString(d.error(), ""));
    }

    public static void main(String[] args) throws Exception {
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
