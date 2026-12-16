package relgate;

import java.util.*;
import java.util.regex.Pattern;

/** A reusable read-only snapshot of a policy and its relationship tuples. */
public final class Engine {
    /**
     * Access decision with matching rule IDs in source order.
     * @param allowed definitive authorization result
     * @param permits matching permit IDs
     * @param forbids matching forbid IDs
     * @param error null on normal evaluation, including ordinary denial
     */
    public record Decision(boolean allowed, List<String> permits, List<String> forbids, String error) {}
    private record Key(String object, String relation) {}
    private record Derivation(String target, String parent) {}
    private record Test(String left, String op, String right) {}
    private record Rule(String effect, String id, String action, String kind, List<Test> tests) {}

    private final Map<Key,List<String>> edges = new HashMap<>();
    private final Map<Key,List<Derivation>> derives = new HashMap<>();
    private final List<Rule> rules = new ArrayList<>();
    private final Map<Key,List<Integer>> index = new HashMap<>();
    private final Map<Key,Set<String>> relations = new HashMap<>();
    private final Map<String,String> fields = new HashMap<>();
    private final Set<String> actions = new HashSet<>();
    private String principalType, resourceType, tenant;
    private long limit = Long.MAX_VALUE;

    private boolean declare(String[] w) {
        if (w[0].equals("limit")) {
            if (limit != Long.MAX_VALUE || w.length != 2 || !w[1].matches("[1-9][0-9]{0,9}")) return false;
            limit = Long.parseLong(w[1]);
            return limit <= 1_000_000_000;
        }
        if (w[0].equals("schema")) {
            if (principalType != null || w.length < 4 || !atom(w[1]) || !atom(w[2])) return false;
            principalType = w[1];
            resourceType = w[2];
            for (int i = 3; i < w.length; i++) if (!atom(w[i]) || !actions.add(w[i])) return false;
            return true;
        }
        if (principalType == null) return false;
        switch (w[0]) {
            case "field":
                return w.length == 3 && field(w[1]) && w[1].contains(".") &&
                    Set.of("string","bool","int","time").contains(w[2]) && fields.put(w[1],w[2]) == null;
            case "tenant":
                if (w.length != 2 || !atom(w[1]) || tenant != null) return false;
                tenant = w[1];
                return true;
            case "relation":
                if (w.length < 4 || !atom(w[1]) || !atom(w[2])) return false;
                Set<String> types = new HashSet<>();
                for (int i = 3; i < w.length; i++)
                    if (!w[i].matches("[A-Za-z0-9_-]+(#[A-Za-z0-9_-]+)?") || !types.add(w[i])) return false;
                return relations.put(new Key(w[1],w[2]),types) == null;
            default: return false;
        }
    }

    private boolean derivation(String[] w) {
        if (principalType == null) return true;
        if (!relations.containsKey(new Key(w[1],w[2]))) return false;
        if (w.length == 4) return relations.containsKey(new Key(w[1],w[3]));
        var types = relations.get(new Key(w[1],w[5]));
        return types != null && types.stream().allMatch(t -> relations.containsKey(new Key(t,w[3])));
    }

    private String typeOf(String s) {
        return switch (s) {
            case "principal" -> "@" + principalType;
            case "resource" -> "@" + resourceType;
            default -> fields.get(s);
        };
    }

    private static boolean valid(String t, String v) {
        if (v == null) return false;
        return switch (t) {
            case "string" -> true;
            case "bool" -> v.equals("true") || v.equals("false");
            case "int","time" -> {
                try { yield Long.toString(Long.parseLong(v)).equals(v); }
                catch (NumberFormatException ex) { yield false; }
            }
            default -> entity(v) && t.equals("@" + kind(v));
        };
    }

    private boolean validRule(Rule r) {
        if (principalType == null) return true;
        if (!r.action.equals("*") && !actions.contains(r.action)) return false;
        if (!r.kind.equals("*") && !r.kind.equals(resourceType)) return false;
        for (var c : r.tests) {
            if (c.left == null) {
                if (c.op.equals("rel") && !relations.containsKey(new Key(resourceType,c.right))) return false;
                continue;
            }
            String t = typeOf(c.left);
            if (t == null) return false;
            switch (c.op) {
                case "in","notin":
                    for (String v : c.right.split(",",-1))
                        if (!(atom(v) || entity(v)) || !valid(t,v)) return false;
                    continue;
                case "==","!=": break;
                case "<","<=",">",">=":
                    if (!t.equals("int") && !t.equals("time")) return false;
                    break;
                default: return false;
            }
            if (field(c.right) ? !t.equals(typeOf(c.right)) : !valid(t,c.right)) return false;
        }
        return true;
    }

    private static boolean compare(String a, String op, String b) {
        return switch (op) {
            case "==" -> a.equals(b);
            case "!=" -> !a.equals(b);
            case "in","notin" -> Arrays.asList(b.split(",")).contains(a) == op.equals("in");
            case "<" -> Long.parseLong(a) < Long.parseLong(b);
            case "<=" -> Long.parseLong(a) <= Long.parseLong(b);
            case ">" -> Long.parseLong(a) > Long.parseLong(b);
            case ">=" -> Long.parseLong(a) >= Long.parseLong(b);
            default -> throw new IllegalStateException(op);
        };
    }

    private static Decision deny(String reason) {
        return new Decision(false, List.of(), List.of(), reason);
    }

    private static final class Budget {
        long left;
        Budget(long limit) { left = limit; }
        boolean spend() { return --left >= 0; }
    }

    private Engine() {}

    /**
     * A completed scoped rule in an explanation.
     * @param id rule ID
     * @param effect permit or forbid
     * @param matched combined predicate result
     * @param conditions individual test results in source order
     */
    public record RuleResult(String id,String effect,boolean matched,List<Boolean> conditions) {}
    /**
     * Evaluation details for trusted diagnostics.
     * @param decision final result
     * @param rules completed evaluations, possibly partial on error
     */
    public record Explanation(Decision decision,List<RuleResult> rules) {}
    /**
     * Atomically publishes immutable snapshots.
     */
    public static final class Store {
        private final java.util.concurrent.atomic.AtomicReference<Engine> current;
        /**
         * Create a holder.
         * @param engine starting snapshot
         */
        public Store(Engine engine) {
            current = new java.util.concurrent.atomic.AtomicReference<>(Objects.requireNonNull(engine));
        }
        /**
         * Read once per request.
         * @return the current snapshot
         */
        public Engine snapshot() { return current.get(); }
        /**
         * Publish a new snapshot.
         * @param engine compiled snapshot
         */
        public void replace(Engine engine) { current.set(Objects.requireNonNull(engine)); }
        /**
         * Apply one atomic batch.
         * @param remove tuple lines to revoke
         * @param add tuple lines to grant after revocation
         */
        public void update(String remove, String add) {
            current.updateAndGet(old -> old.withUpdates(remove,add));
        }
    }

    /**
     * Create a modified copy.
     * @param remove tuple lines to revoke
     * @param add tuple lines to grant after revocation
     * @return new snapshot, leaving this instance unchanged
     */
    public Engine withUpdates(String remove, String add) {
        Engine e = new Engine();
        e.principalType = principalType;
        e.resourceType = resourceType;
        e.tenant = tenant;
        e.limit = limit;
        e.actions.addAll(actions);
        e.fields.putAll(fields);
        e.relations.putAll(relations);
        e.rules.addAll(rules);
        e.index.putAll(index);
        e.derives.putAll(derives);
        e.edges.putAll(edges);
        e.apply(remove,true,new HashSet<>());
        e.apply(add,false,new HashSet<>());
        return e;
    }
    /**
     * Compile a v1 JSON snapshot.
     * @param source original JSON document
     * @return immutable engine
     * @throws IllegalArgumentException on invalid input
     */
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

    private static final Pattern SPACE = Pattern.compile("[ \\t\\r]+");
    private static final Pattern LEADING = Pattern.compile("^[ \\t\\r]+");
    private static String[] words(String line) {
        String clean = LEADING.matcher(line).replaceFirst("");
        return clean.isEmpty() || clean.startsWith("//") ? new String[0] : SPACE.split(clean);
    }

    /**
     * Validate a policy and its relationship tuples.
     * @param policy policy text with optional schema
     * @param tuples relationship tuple lines
     * @return immutable engine
     * @throws IllegalArgumentException on invalid input
     */
    public static Engine compile(String policy, String tuples) {
        Engine e = new Engine();
        Set<String> ids = new HashSet<>();
        boolean body = false;
        int line = 0;
        for (String raw : policy.split("\n")) {
            line++;
            String[] w = words(raw);
            if (w.length == 0) continue;
            var err = new IllegalArgumentException("invalid policy line " + line);
            if (!body && Set.of("limit","schema","field","tenant","relation").contains(w[0])) {
                if (!e.declare(w)) throw err;
                continue;
            }
            body = true;
            if (w[0].equals("derive")) {
                if (w.length != 4 && !(w.length == 6 && w[4].equals("from"))) throw err;
                for (String s : w) if (!atom(s)) throw err;
                if (!e.derivation(w)) throw err;
                e.derives.computeIfAbsent(new Key(w[1], w[2]), k -> new ArrayList<>())
                    .add(new Derivation(w[3], w.length == 6 ? w[5] : null));
                continue;
            }
            if (w.length < 4 || !(w[0].equals("permit") || w[0].equals("forbid")) ||
                !atom(w[1]) || !ids.add(w[1]) || !(atom(w[2]) || w[2].equals("*")) ||
                !(atom(w[3]) || w[3].equals("*"))) throw err;
            List<Test> tests = new ArrayList<>();
            for (int i = 4; i < w.length;) {
                if (i + 2 >= w.length) throw err;
                if (i > 4 && e.principalType != null && w[i].equals("or")) tests.add(new Test(null,"or",null));
                else if (!w[i].equals(i == 4 ? "when" : "and")) throw err;
                if (w[i+1].equals("rel") && atom(w[i+2])) {
                    tests.add(new Test(null, "rel", w[i+2]));
                    i += 3;
                } else if (i + 3 < w.length && field(w[i+1]) &&
                           (e.principalType != null || w[i+2].equals("==") || w[i+2].equals("!=")) &&
                           (field(w[i+3]) || atom(w[i+3]) || entity(w[i+3]) || (e.principalType != null && Set.of("in","notin").contains(w[i+2])))) {
                    tests.add(new Test(w[i+1], w[i+2], w[i+3]));
                    i += 4;
                } else throw err;
            }
            var rule = new Rule(w[0], w[1], w[2], w[3], tests);
            if (!e.validRule(rule)) throw err;
            e.index.computeIfAbsent(new Key(w[2],w[3]), k -> new ArrayList<>()).add(e.rules.size());
            e.rules.add(rule);
        }
        for (var types : e.relations.values()) for (String t : types) {
            var pieces = t.split("#");
            if (pieces.length == 2 && !e.relations.containsKey(new Key(pieces[0],pieces[1])))
                throw new IllegalArgumentException("invalid schema");
        }
        e.apply(tuples,false,null);
        return e;
    }

    private void apply(String tuples, boolean remove, Set<Key> touched) {
        int line = 0;
        for (String raw : tuples.split("\n")) {
            line++;
            String[] w = words(raw);
            if (w.length == 0) continue;
            int sep = w[0].indexOf('#');
            String subject = sep < 0 ? w[0] : w[0].substring(0,sep);
            if (w.length != 3 || !entity(subject) || (sep >= 0 && !atom(w[0].substring(sep+1))) ||
                !atom(w[1]) || !entity(w[2]))
                throw new IllegalArgumentException("invalid tuple line " + line);
            if (principalType != null && !relations.getOrDefault(new Key(kind(w[2]),w[1]), Set.of())
                    .contains(kind(subject) + (sep >= 0 ? w[0].substring(sep) : "")))
                throw new IllegalArgumentException("invalid tuple line " + line);
            Key key = new Key(w[2],w[1]);
            if (touched != null && touched.add(key))
                edges.put(key, new ArrayList<>(edges.getOrDefault(key,List.of())));
            var subjects = edges.computeIfAbsent(key, k -> new ArrayList<>());
            if (remove) {
                subjects.removeIf(w[0]::equals);
                if (subjects.isEmpty()) edges.remove(key);
            } else if (touched == null || !subjects.contains(w[0])) subjects.add(w[0]);
        }
    }

    private static String kind(String entity) {
        return entity.substring(0, entity.indexOf(':'));
    }

    private boolean related(String principal, String relation, String object, Budget budget) {
        Deque<Key> pending = new ArrayDeque<>();
        Set<Key> seen = new HashSet<>();
        pending.add(new Key(object, relation));
        while (!pending.isEmpty()) {
            Key key = pending.remove();
            if (!seen.add(key)) continue;
            for (String subject : edges.getOrDefault(key, List.of())) {
                if (!budget.spend()) return false;
                if (subject.equals(principal)) return true;
                int sep = subject.indexOf('#');
                if (sep >= 0) pending.add(new Key(subject.substring(0, sep), subject.substring(sep+1)));
            }
            Key model = new Key(kind(key.object), key.relation);
            for (Derivation d : derives.getOrDefault(model, List.of())) {
                if (!budget.spend()) return false;
                if (d.parent == null) {
                    pending.add(new Key(key.object, d.target));
                } else {
                    for (String parent : edges.getOrDefault(new Key(key.object, d.parent), List.of())) {
                        if (!budget.spend()) return false;
                        if (!parent.contains("#")) pending.add(new Key(parent, d.target));
                    }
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

    /**
     * Evaluate a request.
     * @param principal authenticated entity ID
     * @param action requested action
     * @param resource target entity ID
     * @param attrs trusted, fully qualified string attributes
     * @return authoritative access decision
     */
    public Decision check(String principal, String action, String resource, Map<String,String> attrs) {
        return evaluate(principal,action,resource,attrs,null);
    }

    /**
     * Evaluate and trace a request.
     * @param principal authenticated entity ID
     * @param action requested action
     * @param resource target entity ID
     * @param attrs trusted, fully qualified string attributes
     * @return decision and condition results
     */
    public Explanation explain(String principal, String action, String resource, Map<String,String> attrs) {
        List<RuleResult> trace = new ArrayList<>();
        var d = evaluate(principal,action,resource,attrs,trace);
        return new Explanation(d,List.copyOf(trace));
    }

    private Decision evaluate(String principal, String action, String resource, Map<String,String> attrs,
                              List<RuleResult> trace) {
        if (!entity(principal) || !entity(resource) || !atom(action))
            return new Decision(false, List.of(), List.of(), "invalid request");
        List<String> permits = new ArrayList<>(), forbids = new ArrayList<>();
        Map<String,Boolean> cache = new HashMap<>();
        String error = null;
        String type = kind(resource);
        if (principalType != null) {
            if (!principalType.equals(kind(principal)) || !resourceType.equals(type) || !actions.contains(action))
                return deny("invalid request");
            if (tenant != null) {
                String x = attrs.get("principal." + tenant);
                if (x == null || x.isEmpty() || !x.equals(attrs.get("resource." + tenant))) return deny("tenant mismatch");
            }
            for (var kv : attrs.entrySet())
                if (fields.containsKey(kv.getKey()) && !valid(fields.get(kv.getKey()),kv.getValue())) return deny("invalid attribute");
        }
        Budget budget = new Budget(limit);
        List<Integer> candidates = new ArrayList<>();
        for (Key key : List.of(new Key(action,type), new Key(action,"*"), new Key("*",type), new Key("*","*"))) {
            var bucket = index.getOrDefault(key,List.of());
            if (bucket.size() > limit - candidates.size()) return deny("evaluation limit");
            candidates.addAll(bucket);
        }
        Collections.sort(candidates);
        for (int idx : candidates) {
            if (!budget.spend()) return deny("evaluation limit");
            Rule rule = rules.get(idx);
            boolean any = false;
            List<Boolean> conditions = trace == null ? null : new ArrayList<>();
            boolean matched = true;
            for (Test t : rule.tests) {
                if (!budget.spend()) return deny("evaluation limit");
                if (t.op.equals("or")) { any |= matched; matched = true; continue; }
                boolean pass;
                if (t.op.equals("rel")) {
                    pass = cache.computeIfAbsent(t.right, r -> related(principal, r, resource, budget));
                    if (budget.left < 0) return deny("evaluation limit");
                } else {
                    String a = value(t.left, principal, resource, attrs);
                    String b = t.op.equals("in") || t.op.equals("notin") ? t.right : value(t.right, principal, resource, attrs);
                    if (a == null || b == null) {
                        error = "missing attribute";
                        pass = false;
                    } else pass = compare(a, t.op, b);
                }
                matched &= pass;
                if (conditions != null) conditions.add(pass);
            }
            if (trace != null) trace.add(new RuleResult(rule.id,rule.effect,matched || any,List.copyOf(conditions)));
            if (matched || any) (rule.effect.equals("permit") ? permits : forbids).add(rule.id);
        }
        boolean allowed = error == null && !permits.isEmpty() && forbids.isEmpty();
        return new Decision(allowed, List.copyOf(permits), List.copyOf(forbids), error);
    }
}
