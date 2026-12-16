import java.nio.file.*;
import java.util.*;
import relgate.Engine;

class Bench {
    public static void main(String[] args) throws Exception {
        String[] users = {"user:alice","user:bob"};
        for (String scenario : List.of("direct","group","deep")) {
            int n = scenario.equals("deep") ? 500 : 20000;
            for (String mode : List.of("Relgate", "Prepared")) {
                Engine engine = mode.equals("Prepared")
                    ? Engine.compile(Files.readString(Path.of("build/prepared.rg")),
                                     Files.readString(Path.of("build", scenario+".tuples")))
                    : Engine.compileJson(Files.readString(Path.of("bench", scenario+".json")));
                // Extra untimed iterations let the JVM compile hot methods.
                for (int round = 1 - 200000 / n; round <= 9; round++) {
                    long start = System.nanoTime();
                    for (int i = 0; i < n; i++) {
                        var d = engine.check(users[i & 1], "read", "doc:plan", Map.of());
                        if (d.allowed() != ((i & 1) == 0) || d.error() != null)
                            throw new AssertionError(d);
                    }
                    double ns = (System.nanoTime() - start) / (double) n;
                    if (round > 0) System.out.printf(Locale.ROOT, mode+" JVM,%s,%d,%.2f%n", scenario, round, ns);
                }
            }
        }
    }
}
