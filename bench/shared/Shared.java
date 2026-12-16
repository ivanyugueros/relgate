import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.Supplier;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;
import relgate.Engine;

class Shared {
    static final String GRANT = "user:1042 member group:staff";

    static Engine.Decision check(Engine e, String user, String doc) {
        var d = e.check(user, "read", doc, Map.of());
        if (d.error() != null) throw new AssertionError(d);
        return d;
    }

    record Edge(String user, String doc) {}

    // Single writer. Retain the immutable engine and copy only inherited edges.
    record View(Engine engine, Set<Edge> inherited) {
        View repair(List<String> fanout, String tuple, boolean add) {
            String[] parts = tuple.split(" ", 2);
            if (!parts[1].equals("member group:staff")) throw new AssertionError(tuple);
            var next = new HashSet<>(inherited);
            for (String doc : fanout) {
                var edge = new Edge(parts[0], doc);
                if (add) next.add(edge);
                else next.remove(edge);
            }
            return new View(engine, Set.copyOf(next));
        }

        Engine.Decision decision(String user, String doc) {
            var d = check(engine, user, doc);
            if (!d.allowed() && inherited != null && inherited.contains(new Edge(user, doc)))
                return new Engine.Decision(true, List.of("p"), List.of(), null);
            return d;
        }
    }

    static void await(AtomicInteger observed, int epoch) {
        while (observed.get() != epoch) Thread.yield();
    }

    public static void main(String[] args) throws Exception {
        String mode = args[0];
        String policy = Files.readString(Path.of(mode + ".rg"));
        String oracle = Files.readString(Path.of("oracle.rg"));
        String tuples = Files.readString(Path.of("data.tuples"));
        var docs = Files.readAllLines(Path.of("docs"));
        boolean incremental = mode.equals("incremental");
        var store = new Engine.Store(Engine.compile(policy, incremental ? tuples : tuples + GRANT));
        var latest = new AtomicReference<View>();
        var fanout = new ArrayList<String>();
        if (incremental) {
            var probe = Engine.compile(oracle, tuples + "user:probe member group:staff");
            for (String doc : docs)
                if (check(probe, "user:probe", doc).allowed()) fanout.add(doc);
            var base = new View(store.snapshot(), Set.of());
            latest.set(base.repair(fanout, GRANT, true));
        }
        Supplier<View> snapshot = () -> incremental ? latest.get() : new View(store.snapshot(), null);
        var observed = new AtomicInteger();
        var reader = new Thread(() -> {
            int epoch = 0;
            while (!Thread.currentThread().isInterrupted()) {
                var pinned = snapshot.get();
                boolean allowed = pinned.decision("user:1042", docs.get(0)).allowed();
                for (int j = 1; j < docs.size(); j++) {
                    if (pinned.decision("user:1042", docs.get(j)).allowed() != allowed)
                        throw new AssertionError("mixed snapshot");
                }
                if (allowed == (epoch % 2 == 0)) observed.set(++epoch);
            }
        });
        reader.setDaemon(true);
        reader.setUncaughtExceptionHandler((t, e) -> { e.printStackTrace(); System.exit(1); });
        reader.start();
        await(observed, 1);
        for (int i = 0; i < 110; i++) {
            boolean allow = i % 2 == 1;
            String add = allow ? GRANT : "";
            String data = tuples + add;
            var old = snapshot.get();
            long start = System.nanoTime();
            if (incremental) latest.set(old.repair(fanout, GRANT, allow));
            else if (mode.equals("recompile")) store.replace(Engine.compile(policy, data));
            else store.update(allow ? "" : GRANT, add);
            long write = System.nanoTime() - start;
            await(observed, i + 2);
            long visible = System.nanoTime() - start;
            var current = snapshot.get();
            var fresh = Engine.compile(oracle, data);
            for (String doc : docs) {
                if (old.decision("user:1042", doc).allowed() == allow ||
                    current.decision("user:1042", doc).allowed() != allow)
                    throw new AssertionError("stale grant");
                for (String user : List.of("user:1042", "user:u0", "user:none"))
                    if (!current.decision(user, doc).equals(check(fresh, user, doc)))
                        throw new AssertionError("oracle mismatch");
            }
            if (i >= 10) System.out.println(write + "," + visible);
        }
        reader.interrupt();
        reader.join();
        System.out.print(Files.readString(Path.of("/proc/self/status")));
    }
}
