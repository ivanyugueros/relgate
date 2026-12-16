import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;
import relgate.Engine;

class Consumer {
    public static void main(String[] args) throws Exception {
        var engine = Engine.compileJson(Files.readString(Path.of("docs.json")));
        var attrs = Map.of("principal.tenant", "x", "resource.tenant", "x", "context.mfa", "true");
        var ds = engine.evaluateBatch(List.of(
            new Engine.Request("user:1042", "read", "doc:plan", attrs),
            new Engine.Request("user:2087", "read", "doc:plan", attrs)));
        if (ds.size() != 2 || !ds.get(0).allowed() || ds.get(0).error() != null ||
            ds.get(1).allowed() || ds.get(1).error() != null ||
            !ds.get(1).forbids().equals(List.of("blocked"))) throw new AssertionError(ds);
    }
}
