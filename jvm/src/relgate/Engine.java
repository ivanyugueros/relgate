package relgate;

import java.util.*;
import java.util.regex.Pattern;

/** A reusable read-only snapshot of a policy and its relationship tuples. */
public final class Engine {
    public record Decision(boolean allowed, List<String> permits, List<String> forbids, String error) {}
    private record Key(String object, String relation) {}
    private record Derivation(String target, String parent) {}
    private record Test(String left, String op, String right) {}
    private record Rule(String effect, String id, String action, String kind, List<Test> tests) {}

    private final Map<Key,List<String>> edges = new HashMap<>();
    private final Map<Key,List<Derivation>> derives = new HashMap<>();
    private final List<Rule> rules = new ArrayList<>();
    private Engine() {}
    public static Engine compileJson(String source) { return JsonSnapshot.compile(source); }

    private static final Pattern ATOM = Pattern.compile("[A-Za-z0-9_-]+");
    private static boolean atom(String s) {
        return s != null && ATOM.matcher(s).matches();
    }

    private static final Pattern ENTITY = Pattern.compile("[A-Za-z0-9_-]+:[A-Za-z0-9_-]+");
    private static boolean entity(String s) {
        return s != null && ENTITY.matcher(s).matches();
    }

    static boolean field(String s) {
        return s.equals("principal") || s.equals("resource") ||
            s.matches("(principal|resource|context)[.][A-Za-z0-9_-]+");
    }

    private static String[] words(String line) {
        String clean = line.replaceFirst("^[ \\t\\r]+", "");
        return clean.isEmpty() || clean.startsWith("//") ? new String[0] : clean.split("[ \\t\\r]+");
    }

    /** Throws IllegalArgumentException with the source line on malformed input. */
    public static Engine compile(String policy, String tuples) {
        Engine e = new Engine();
        Set<String> ids = new HashSet<>();
        int line = 0;
        for (String raw : policy.split("\n")) {
            line++;
            String[] w = words(raw);
            if (w.length == 0) continue;
            var err = new IllegalArgumentException("invalid policy line " + line);
            if (w[0].equals("derive")) {
                if (w.length != 4 && !(w.length == 6 && w[4].equals("from"))) throw err;
                for (String s : w) if (!atom(s)) throw err;
                e.derives.computeIfAbsent(new Key(w[1], w[2]), k -> new ArrayList<>())
                    .add(new Derivation(w[3], w.length == 6 ? w[5] : null));
                continue;
            }
            if (w.length < 4 || !(w[0].equals("permit") || w[0].equals("forbid")) ||
                !atom(w[1]) || !ids.add(w[1]) || !(atom(w[2]) || w[2].equals("*")) ||
                !(atom(w[3]) || w[3].equals("*"))) throw err;
            List<Test> tests = new ArrayList<>();
            for (int i = 4; i < w.length;) {
                if (i + 2 >= w.length || !w[i].equals(i == 4 ? "when" : "and")) throw err;
                if (w[i+1].equals("rel") && atom(w[i+2])) {
                    tests.add(new Test(null, "rel", w[i+2]));
                    i += 3;
                } else if (i + 3 < w.length && field(w[i+1]) &&
                           (w[i+2].equals("==") || w[i+2].equals("!=")) &&
                           (field(w[i+3]) || atom(w[i+3]) || entity(w[i+3]))) {
                    tests.add(new Test(w[i+1], w[i+2], w[i+3]));
                    i += 4;
                } else throw err;
            }
            e.rules.add(new Rule(w[0], w[1], w[2], w[3], tests));
        }
        line = 0;
        for (String raw : tuples.split("\n")) {
            line++;
            String[] w = words(raw);
            if (w.length == 0) continue;
            String[] parts = w[0].split("#", 2);
            if (w.length != 3 || !entity(parts[0]) || (parts.length == 2 && !atom(parts[1])) ||
                !atom(w[1]) || !entity(w[2]))
                throw new IllegalArgumentException("invalid tuple line " + line);
            e.edges.computeIfAbsent(new Key(w[2], w[1]), k -> new ArrayList<>()).add(w[0]);
        }
        return e;
    }

    private static String kind(String entity) {
        return entity.substring(0, entity.indexOf(':'));
    }

    private boolean related(String principal, String relation, String object) {
        Deque<Key> pending = new ArrayDeque<>();
        Set<Key> seen = new HashSet<>();
        pending.add(new Key(object, relation));
        while (!pending.isEmpty()) {
            Key key = pending.remove();
            if (!seen.add(key)) continue;
            for (String subject : edges.getOrDefault(key, List.of())) {
                if (subject.equals(principal)) return true;
                int sep = subject.indexOf('#');
                if (sep >= 0) pending.add(new Key(subject.substring(0, sep), subject.substring(sep+1)));
            }
            Key model = new Key(kind(key.object), key.relation);
            for (Derivation d : derives.getOrDefault(model, List.of())) {
                if (d.parent == null) {
                    pending.add(new Key(key.object, d.target));
                } else {
                    for (String parent : edges.getOrDefault(new Key(key.object, d.parent), List.of()))
                        if (!parent.contains("#")) pending.add(new Key(parent, d.target));
                }
            }
        }
        return false;
    }

    private static String value(String s, String p, String r, Map<String,String> attrs) {
        return switch (s) {
            case "principal" -> p;
            case "resource" -> r;
            default -> s.contains(".") ? attrs.get(s) : s;
        };
    }

    public Decision check(String principal, String action, String resource, Map<String,String> attrs) {
        if (!entity(principal) || !entity(resource) || !atom(action))
            return new Decision(false, List.of(), List.of(), "invalid request");
        List<String> permits = new ArrayList<>(), forbids = new ArrayList<>();
        Map<String,Boolean> cache = new HashMap<>();
        String error = null;
        for (Rule rule : rules) {
            if (!rule.action.equals("*") && !rule.action.equals(action)) continue;
            if (!rule.kind.equals("*") && !rule.kind.equals(kind(resource))) continue;
            boolean matched = true;
            for (Test t : rule.tests) {
                if (t.op.equals("rel")) {
                    matched &= cache.computeIfAbsent(t.right, r -> related(principal, r, resource));
                } else {
                    String a = value(t.left, principal, resource, attrs);
                    String b = value(t.right, principal, resource, attrs);
                    if (a == null || b == null) {
                        error = "missing attribute";
                        matched = false;
                    } else matched &= a.equals(b) == t.op.equals("==");
                }
            }
            if (matched) (rule.effect.equals("permit") ? permits : forbids).add(rule.id);
        }
        boolean allowed = error == null && !permits.isEmpty() && forbids.isEmpty();
        return new Decision(allowed, List.copyOf(permits), List.copyOf(forbids), error);
    }
}
