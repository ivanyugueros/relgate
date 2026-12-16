import java.nio.file.*;
import java.util.*;
import java.util.concurrent.*;
import relgate.Engine;

class Scale {
    static final String[] USERS = {"user:alice","user:bob"};
    static void run(Engine e, long[] samples, int from, int to) {
        for (int i = from; i < to; i++) {
            long t = System.nanoTime();
            var d = e.check(USERS[i & 1], "read", "doc:plan", Map.of());
            if (samples != null) samples[i] = System.nanoTime() - t;
            if (d.allowed() != ((i & 1) == 0) || d.error() != null) throw new AssertionError(d);
        }
    }

    public static void main(String[] args) throws Exception {
        var policy = Files.readString(Path.of("build/scale.rg"));
        var tuples = Files.readString(Path.of("build/scale.tuples"));
        long start = System.nanoTime();
        var e = Engine.compile(policy, tuples);
        long compile = (System.nanoTime() - start) / 1000000;
        run(e,null,0,20000);
        for (int workers : new int[]{1,4,1000}) {
            long[] samples = new long[100000];
            CountDownLatch ready = new CountDownLatch(workers), gate = new CountDownLatch(1);
            List<Future<?>> jobs = new ArrayList<>();
            try (var pool = Executors.newVirtualThreadPerTaskExecutor()) {
                for (int i = 0; i < workers; i++) {
                    int from = i * samples.length / workers;
                    jobs.add(pool.submit(() -> {
                        ready.countDown();
                        gate.await();
                        run(e,samples,from,from+samples.length/workers);
                        return null;
                    }));
                }
                ready.await();
                start = System.nanoTime();
                gate.countDown();
                for (var job : jobs) job.get();
            }
            double throughput = 1e14 / (System.nanoTime() - start);
            Arrays.sort(samples);
            System.out.printf(Locale.ROOT,"JVM,%d,%d,%.0f,%d,%d,%d,%d,%d%n",workers,compile,throughput,samples[49999],samples[94999],samples[98999],samples[99899],samples[99999]);
        }
    }
}
