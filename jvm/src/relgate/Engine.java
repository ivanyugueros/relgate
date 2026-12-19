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
    record Key(String object, String relation) {}
    private record Derivation(String target, String parent) {}
    record Test(String left, String op, String right) {}
    record Rule(String effect, String id, String action, String kind, List<Test> tests) {}

    // Immutable published engines share policy tables and untouched edge buckets.
    private final List<Map<Key,List<String>>> buckets;
    private final Map<Key,List<Derivation>> derives;
    private final List<Rule> rules;
    private final Map<Key,List<Integer>> index;
    private final Map<Key,Set<String>> relations;
    private final Map<String,String> fields;
    private final Set<String> actions;
    private String principalType, resourceType, tenant;

    // Block policies use one field set and rule index per principal/resource
    // pair. The relationship graph, prepared indexes and budget remain global.
    private record Scope(Map<String,String> fields, Set<String> actions,
                         List<Rule> rules, Map<Key,List<Integer>> index) {}
    private Map<Key,Scope> scopes = Map.of();
    private Map<String,Set<String>> roleMembers = Map.of();
    private record Closure(Map<String,Long> first, long miss, Set<Key> deps) {}
    private final Map<Key,Long> plans;
    private Map<Key,Closure> prepared = Map.of();
    private Map<Key,Set<Key>> dependents = Map.of();
    private long limit = Long.MAX_VALUE;

    private boolean declare(String[] w) {
        if (w[0].equals("prepare")) {
            if (w.length != 4 || !entity(w[1]) || !atom(w[2]) || !w[3].matches("[1-9][0-9]{0,6}")) return false;
            long cap = Long.parseLong(w[3]);
            return cap <= 1_000_000 && plans.putIfAbsent(new Key(w[1],w[2]),cap) == null;
        }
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
            case "computed":
                return w.length == 3 && atom(w[1]) && atom(w[2]) &&
                    relations.putIfAbsent(new Key(w[1],w[2]),Set.of()) == null;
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
        return types != null && !types.isEmpty() && types.stream().allMatch(t -> relations.containsKey(new Key(t,w[3])));
    }

    private static String typeOf(String s, String principalType, String resourceType, Map<String,String> fields) {
        return switch (s) {
            case "principal" -> "@" + principalType;
            case "resource" -> "@" + resourceType;
            default -> fields.get(s);
        };
    }

    private static final Pattern DECIMAL = Pattern.compile("-?(0|[1-9][0-9]{0,12})([.][0-9]{1,6})?");
    private static String millionths(String v) {
        if (v == null || !DECIMAL.matcher(v).matches()) return null;
        try {
            return Long.toString(new java.math.BigDecimal(v).movePointRight(6).longValueExact());
        } catch (ArithmeticException ex) {
            return null;
        }
    }

    private static boolean valid(String t, String v) {
        if (v == null) return false;
        return switch (t) {
            case "string" -> true;
            case "bool" -> v.equals("true") || v.equals("false");
            case "decimal" -> millionths(v) != null;
            case "int","time" -> {
                try { yield Long.toString(Long.parseLong(v)).equals(v); }
                catch (NumberFormatException ex) { yield false; }
            }
            default -> entity(v) && t.equals("@" + kind(v));
        };
    }

    private boolean validRule(Rule r, String principalType, String resourceType,
                              Set<String> actions, Map<String,String> fields) {
        if (principalType == null) return true;
        if (!r.action.equals("*") && !actions.contains(r.action)) return false;
        if (!r.kind.equals("*") && !r.kind.equals(resourceType)) return false;
        for (var c : r.tests) {
            if (c.left == null) {
                if (c.op.equals("rel") && !relations.containsKey(new Key(resourceType,c.right))) return false;
                continue;
            }
            String t = typeOf(c.left,principalType,resourceType,fields);
            if (t == null) return false;
            switch (c.op) {
                case "in","notin":
                    if (t.equals("decimal")) return false;
                    for (String v : c.right.split(",",-1))
                        if (!(atom(v) || entity(v)) || !valid(t,v)) return false;
                    continue;
                case "boolean":
                    if (!(this.principalType.equals("*") && t.equals("bool"))) return false;
                    break;
                case "==","!=": break;
                case "<","<=",">",">=":
                    if (!t.equals("int") && !t.equals("time") && !t.equals("decimal")) return false;
                    break;
                default: return false;
            }
            if (field(c.right)) {
                if (!t.equals(typeOf(c.right,principalType,resourceType,fields))) return false;
            } else if ((!t.equals("decimal") && c.right.contains(".")) || !valid(t,c.right)) {
                return false;
            }
        }
        return true;
    }

    private static boolean compare(String a, String op, String b) {
        return switch (op) {
            case "==", "boolean" -> a.equals(b);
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

    private Engine() {
        // This template is never bound directly or exposed to callers.
        buckets = List.of();
        plans = new HashMap<>();
        derives = new HashMap<>();
        rules = new ArrayList<>();
        index = new HashMap<>();
        relations = new HashMap<>();
        fields = new HashMap<>();
        actions = new HashSet<>();
    }

    private Engine(Engine old, List<Map<Key,List<String>>> buckets) {
        this.buckets = buckets;
        derives = old.derives;
        rules = old.rules;
        index = old.index;
        relations = old.relations;
        fields = old.fields;
        actions = old.actions;
        scopes = old.scopes;
        roleMembers = old.roleMembers;
        principalType = old.principalType;
        resourceType = old.resourceType;
        tenant = old.tenant;
        limit = old.limit;
        plans = old.plans;
        prepared = old.prepared;
        dependents = old.dependents;
    }

    private static int slot(Key key) {
        int h = key.hashCode();
        return (h ^ (h >>> 16)) & 255;
    }

    private List<String> subjects(Key key) {
        return buckets.get(slot(key)).getOrDefault(key, List.of());
    }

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
        Engine e = new Engine(this, new ArrayList<>(buckets));
        Set<Key> touched = new HashSet<>();
        BitSet copied = new BitSet(256);
        e.apply(remove,true,touched,copied);
        e.apply(add,false,touched,copied);
        Set<Key> dirty = new HashSet<>();
        for (Key k : touched) {
            if (dependents.containsKey(k) && !subjects(k).equals(e.subjects(k)))
                dirty.addAll(dependents.get(k));
        }
        if (!dirty.isEmpty()) e.prepare(dirty);
        return e;
    }
    /**
     * Compile a v1, v2 or v3 JSON snapshot.
     * @param source original JSON document
     * @return immutable engine
     * @throws IllegalArgumentException on invalid input
     */
    public static Engine compileJson(String source) { return JsonSnapshot.compile(source); }

    private static final Pattern ATOM = Pattern.compile("[A-Za-z0-9_-]+");
    static boolean atom(String s) {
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
        return Policy.compile(policy).bind(tuples);
    }

    /** Immutable compiled rules and schema, independent of relationship data. */
    public static final class Policy {
        private final Engine template;

        private Policy(Engine template) { this.template = template; }

        /**
         * Validate and index a policy without loading any tuples.
         * @param policy exact policy text
         * @return reusable policy
         * @throws IllegalArgumentException for an invalid policy
         */
        public static Policy compile(String policy) {
            return new Policy(compilePolicy(policy));
        }

        /**
         * Build a fresh snapshot and its prepared indexes.
         * @param tuples tuple text in load order
         * @return independent immutable engine
         * @throws IllegalArgumentException for invalid tuples
         */
        public Engine bind(String tuples) {
            List<Map<Key,List<String>>> buckets = new ArrayList<>(256);
            for (int i = 0; i < 256; i++) buckets.add(new HashMap<>());
            Engine e = new Engine(template, buckets);
            e.apply(tuples,false,null,null);
            e.prepare(e.plans.keySet());
            return e;
        }
    }

    /** Thread-safe, caller-owned LRU of validated policies keyed by exact text. */
    public static final class PolicyCache {
        private final int capacity;
        private final LinkedHashMap<String,Policy> entries = new LinkedHashMap<>(16,0.75f,true);

        /**
         * Create a bounded cache.
         * @param capacity maximum policy count, or zero to bypass storage
         * @throws IllegalArgumentException for a negative capacity
         */
        public PolicyCache(int capacity) {
            if (capacity < 0) throw new IllegalArgumentException("negative cache capacity");
            this.capacity = capacity;
        }

        /**
         * Reuse a cached policy or compile it. Failed compilations leave the cache unchanged.
         * @param policy exact policy text
         * @return reusable policy
         * @throws IllegalArgumentException for an invalid policy
         */
        public synchronized Policy getOrCompile(String policy) {
            if (capacity == 0) return Policy.compile(policy);
            Policy found = entries.get(policy);
            if (found != null) return found;
            Policy compiled = Policy.compile(policy);
            if (entries.size() == capacity) entries.remove(entries.keySet().iterator().next());
            entries.put(policy,compiled);
            return compiled;
        }
    }

    private static Engine compilePolicy(String policy) {
        if (BlockPolicy.matches(policy)) {
            var e = BlockPolicy.compile(policy);
            e.scopes = Map.copyOf(e.scopes);
            return e;
        }
        Engine e = new Engine();
        Set<String> ids = new HashSet<>();
        boolean body = false;
        int line = 0;
        for (String raw : policy.split("\n")) {
            line++;
            String[] w = words(raw);
            if (w.length == 0) continue;
            var err = new IllegalArgumentException("invalid policy line " + line);
            if (!body && Set.of("prepare","limit","schema","field","tenant","relation","computed").contains(w[0])) {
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
            if (!e.validRule(rule,e.principalType,e.resourceType,e.actions,e.fields)) throw err;
            e.index.computeIfAbsent(new Key(w[2],w[3]), k -> new ArrayList<>()).add(e.rules.size());
            e.rules.add(rule);
        }
        e.validateGraph();
        if (e.principalType != null) for (Key k : e.plans.keySet()) {
            if (!e.resourceType.equals(kind(k.object)) || !e.relations.containsKey(new Key(e.resourceType,k.relation)))
                throw new IllegalArgumentException("invalid preparation");
        }
        return e;
    }

    private void validateGraph() {
        for (var entry : relations.entrySet())
            if (entry.getValue().isEmpty() && !derives.containsKey(entry.getKey()))
                throw new IllegalArgumentException("invalid schema");
        for (var types : relations.values()) for (String t : types) {
            var pieces = t.split("#");
            if (pieces.length == 2 && !relations.containsKey(new Key(pieces[0],pieces[1])))
                throw new IllegalArgumentException("invalid schema");
        }
    }

    static Engine blockGraph(List<String[]> declarations, List<String[]> derivations,
                             Map<String,Set<String>> roleMembers) {
        var e = new Engine();
        e.principalType = "*"; // typed graph, request types are selected from scopes
        e.scopes = new HashMap<>();
        e.roleMembers = Map.copyOf(roleMembers);
        for (String[] w : declarations) {
            if (!e.declare(w)) throw new IllegalArgumentException("invalid " + w[0] + " declaration: " + w[1]);
        }
        for (String[] w : derivations) {
            if (!e.derivation(w)) throw new IllegalArgumentException("invalid derivation for " + w[1] + "." + w[2]);
            e.derives.computeIfAbsent(new Key(w[1],w[2]), k -> new ArrayList<>())
                .add(new Derivation(w[3],w.length == 6 ? w[5] : null));
        }
        e.validateGraph();
        for (Key k : e.plans.keySet())
            if (!e.relations.containsKey(new Key(kind(k.object),k.relation)))
                throw new IllegalArgumentException("invalid preparation");
        return e;
    }

    void addScope(String principal, String resource, Set<String> verbs, Map<String,String> attrs,
                  List<BlockPolicy.Policy> selected) {
        var rules = new ArrayList<Rule>();
        Map<Key,List<Integer>> index = new HashMap<>();
        for (var policy : selected) {
            var r = policy.rule();
            if (!validRule(r,principal,resource,verbs,attrs))
                throw new IllegalArgumentException("invalid rule " + r.id + " on line " + policy.line());
            index.computeIfAbsent(new Key(r.action,r.kind), k -> new ArrayList<>()).add(rules.size());
            rules.add(normalizeConstants(r,attrs));
        }
        scopes.put(new Key(principal,resource),new Scope(attrs,verbs,rules,index));
    }

    // Validate as Decimal first, then store exact millionths. The comparison
    // path can use the same canonical signed-integer semantics as Integer.
    private static Rule normalizeConstants(Rule rule, Map<String,String> attrs) {
        List<Test> normalized = null;
        for (int i = 0; i < rule.tests.size(); i++) {
            Test t = rule.tests.get(i);
            if (t.left != null && "decimal".equals(attrs.get(t.left)) && !field(t.right)) {
                if (normalized == null) normalized = new ArrayList<>(rule.tests);
                normalized.set(i,new Test(t.left,t.op,millionths(t.right)));
            }
        }
        return normalized == null ? rule : new Rule(rule.effect,rule.id,rule.action,rule.kind,normalized);
    }

    private void apply(String tuples, boolean remove, Set<Key> touched, BitSet copied) {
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
            int idx = slot(key);
            if (copied != null && !copied.get(idx)) {
                buckets.set(idx, new HashMap<>(buckets.get(idx)));
                copied.set(idx);
            }
            var edges = buckets.get(idx);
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

    private void prepare(Set<Key> dirty) {
        var table = new HashMap<>(prepared);
        var reverse = new HashMap<Key,Set<Key>>();
        dependents.forEach((dep,roots) -> {
            var retained = new HashSet<>(roots);
            retained.removeAll(dirty);
            if (!retained.isEmpty()) reverse.put(dep,retained);
        });
        for (Key key : dirty) {
            table.remove(key);
            long cap = plans.get(key);
            Budget b = new Budget(cap);
            Closure c = new Closure(new HashMap<>(), cap, new HashSet<>());
            walk("",key.relation,key.object,b,c);
            for (Key dep : c.deps)
                reverse.computeIfAbsent(dep,k -> new HashSet<>()).add(key);
            if (b.left >= 0) table.put(key,new Closure(c.first,cap - b.left,Set.of()));
        }
        prepared = table;
        dependents = reverse;
    }

    private boolean related(String principal, String relation, String object, Budget budget) {
        Closure c = prepared.get(new Key(object,relation));
        if (c == null) return walk(principal,relation,object,budget,null);
        Long cost = c.first.get(principal);
        budget.left -= cost == null ? c.miss : cost;
        return cost != null;
    }

    private boolean walk(String principal, String relation, String object, Budget budget, Closure collect) {
        Deque<Key> pending = new ArrayDeque<>();
        Set<Key> seen = new HashSet<>();
        pending.add(new Key(object, relation));
        while (!pending.isEmpty()) {
            Key key = pending.remove();
            if (!seen.add(key)) continue;
            if (collect != null) collect.deps.add(key);
            for (String subject : subjects(key)) {
                if (!budget.spend()) return false;
                if (subject.equals(principal)) return true;
                int sep = subject.indexOf('#');
                if (sep >= 0) pending.add(new Key(subject.substring(0, sep), subject.substring(sep+1)));
                else if (collect != null) collect.first.putIfAbsent(subject,collect.miss - budget.left);
            }
            Key model = new Key(kind(key.object), key.relation);
            for (Derivation d : derives.getOrDefault(model, List.of())) {
                if (!budget.spend()) return false;
                if (d.parent == null) {
                    pending.add(new Key(key.object, d.target));
                } else {
                    var link = new Key(key.object,d.parent);
                    if (collect != null) collect.deps.add(link);
                    for (String parent : subjects(link)) {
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
     * Immutable request for single or batch evaluation.
     * @param principal authenticated entity ID
     * @param action requested action
     * @param resource target entity ID
     * @param attrs trusted attributes copied on construction
     */
    public record Request(String principal, String action, String resource, Map<String,String> attrs) {
        /** Take a defensive copy, preserving invalid attribute values for evaluation. */
        public Request {
            if (attrs != null) attrs = Collections.unmodifiableMap(new HashMap<>(attrs));
        }
    }

    /**
     * Evaluate one request on this snapshot.
     * @param request request to check
     * @return authoritative access decision
     */
    public Decision evaluate(Request request) {
        if (request == null || request.attrs == null) return deny("invalid request");
        return check(request.principal, request.action, request.resource, request.attrs);
    }

    /**
     * Check requests on this snapshot with independent budgets and errors.
     * @param requests requests in input order
     * @return one decision per request in the same order
     */
    public List<Decision> evaluateBatch(List<Request> requests) {
        var decisions = new ArrayList<Decision>(requests.size());
        for (Request request : requests) decisions.add(evaluate(request));
        return List.copyOf(decisions);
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
        var fields = this.fields;
        var rules = this.rules;
        var index = this.index;
        if (principalType != null) {
            if (scopes.isEmpty()) {
                if (!principalType.equals(kind(principal)) || !resourceType.equals(type) || !actions.contains(action))
                    return deny("invalid request");
            } else {
                var scope = scopes.get(new Key(kind(principal), type));
                if (scope == null || !scope.actions.contains(action)) return deny("invalid request");
                fields = scope.fields;
                rules = scope.rules;
                index = scope.index;
            }
            if (tenant != null) {
                String x = attrs.get("principal." + tenant);
                if (x == null || x.isEmpty() || !x.equals(attrs.get("resource." + tenant))) return deny("tenant mismatch");
            }
            Map<String,String> normalized = null;
            for (var kv : attrs.entrySet()) {
                String declared = fields.get(kv.getKey());
                if (declared == null) continue;
                if (declared.equals("decimal")) {
                    String value = millionths(kv.getValue());
                    if (value == null) return deny("invalid attribute");
                    if (normalized == null) normalized = new HashMap<>(attrs);
                    normalized.put(kv.getKey(),value);
                } else if (!valid(declared,kv.getValue())) return deny("invalid attribute");
            }
            if (normalized != null) attrs = normalized;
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
                if (t.op.equals("role")) {
                    String role = attrs.get("principal.role");
                    pass = role != null && roleMembers.get(t.right).contains(role);
                } else if (t.op.equals("rel")) {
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
