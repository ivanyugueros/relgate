import java.nio.file.*;
import java.util.*;
import relgate.Engine;

class Churn {
    public static void main(String[] args) throws Exception {
        String mode = System.getenv("RELGATE_CHURN");
        String file = System.getenv("SHAPE").equals("wide") ? "wide" : "scale";
        String p = Files.readString(Path.of("build/scale.rg"));
        String t = Files.readString(Path.of("build",file+".tuples"));
        if (mode.equals("prepared")) p = "prepare doc:plan viewer 100000\n" + p;
        long start = System.nanoTime();
        var store = new Engine.Store(Engine.compile(p,t));
        System.out.println((System.nanoTime() - start)/1000000);
        String grant = "user:alice member group:g0";
        String[] users = {"user:alice","user:bob"};
        for (String op : List.of("update","check")) {
            boolean update = op.equals("update");
            int n = update ? 1000 : 20000;
            long[] samples = new long[n];
            start = System.nanoTime();
            for (int i = 0; i < n; i++) {
                boolean even = (i & 1) == 0;
                long begin = System.nanoTime();
                if (update) {
                    store.update(even ? grant : "",even ? "" : grant);
                    samples[i] = System.nanoTime() - begin;
                }
                var d = store.snapshot().check(users[update ? 0 : i & 1],"read","doc:plan",Map.of());
                if (!update) samples[i] = System.nanoTime() - begin;
                if (d.allowed() != (update ? !even : even) || d.error() != null) throw new AssertionError(d);
            }
            double rate = n * 1e9 / (System.nanoTime() - start);
            Arrays.sort(samples);
            System.out.printf(Locale.ROOT,"%s,%s,%d,%.0f,%d,%d,%d,%d%n",mode,op,n,rate,
                samples[n/2-1],samples[n*95/100-1],samples[n*99/100-1],samples[n-1]);
        }
    }
}
