package relgate;

import java.util.*;
import java.util.regex.Pattern;

/** Parser for the block language. All parsing and schema checks happen before binding tuples. */
final class BlockPolicy {
    private record Token(String text, int line, int column) {}

    private static final Pattern TOKEN = Pattern.compile(
        "//[^\\n]*|[ \\t\\r]+|\\n|==|!=|<=|>=|[A-Za-z0-9_-]+|[{}.:,*|<>\\[\\]]");

    private final List<Token> tokens = new ArrayList<>();
    private int pos;

    private BlockPolicy(String source) {
        var matcher = TOKEN.matcher(source);
        int line = 1, col = 1;
        for (int i = 0; i < source.length();) {
            if (!matcher.region(i,source.length()).lookingAt())
                throw new IllegalArgumentException("unexpected character at " + line + ":" + col);
            String word = matcher.group();
            if (word.equals("\n")) {
                line++;
                col = 1;
            } else {
                if (!word.startsWith("//") && word.charAt(0) > ' ')
                    tokens.add(new Token(word,line,col));
                col += word.length();
            }
            i = matcher.end();
        }
        tokens.add(new Token("",line,col));
    }

    private IllegalArgumentException error(String message) {
        Token t = tokens.get(pos);
        return new IllegalArgumentException("block policy " + t.line + ":" + t.column + ": " + message);
    }

    private String peek() { return tokens.get(pos).text; }

    private boolean take(String value) {
        if (!value.equals(peek())) return false;
        pos++;
        return true;
    }

    private void expect(String value) {
        if (!take(value)) throw error("expected " + value);
    }

    private String name() {
        String value = peek();
        if (!Engine.atom(value)) throw error("expected identifier");
        pos++;
        return value;
    }

    // Keep legacy comments containing braces from affecting format detection.
    static boolean matches(String source) {
        if (source.indexOf('{') < 0) return false;
        int seen = 0;
        var matcher = TOKEN.matcher(source);
        for (int i = 0; i < source.length();) {
            if (!matcher.region(i,source.length()).lookingAt()) return false;
            i = matcher.end();
            String word = matcher.group();
            if (word.startsWith("//") || word.charAt(0) <= ' ') continue;
            if (seen == 0 && !word.equals("schema")) return false;
            if (seen == 2) return word.equals("{");
            seen++;
        }
        return false;
    }

    static boolean isLexeme(String word) {
        return TOKEN.matcher(word).matches() && !word.startsWith("//") && word.charAt(0) > ' ';
    }

    record Policy(String principal, Engine.Rule rule, int line) {}
    record Role(String name, String parent, List<Engine.Key> grants, int line) {}

    private final Map<String,Map<String,String>> principals = new LinkedHashMap<>();
    private final Map<String,Map<String,String>> resources = new LinkedHashMap<>();
    private final Map<String,String> context = new LinkedHashMap<>();
    private final Map<String,Set<String>> actions = new LinkedHashMap<>();
    private final Map<String,Role> roles = new LinkedHashMap<>();
    private final List<Engine.Key> permissions = new ArrayList<>();
    private final List<Policy> policies = new ArrayList<>();
    private final List<String[]> derivations = new ArrayList<>();
    private final List<String[]> declarations = new ArrayList<>();
    private final Set<String> ids = new HashSet<>();

    static Engine compile(String source) {
        var parser = new BlockPolicy(source);
        parser.parse();
        return parser.lower();
    }

    private void parse() {
        expect("schema");
        name();
        expect("{");
        boolean haveContext = false;
        while (!take("}")) {
            if (take("principal")) entity(false);
            else if (take("resource")) entity(true);
            else if (take("context")) {
                if (haveContext) throw error("duplicate context");
                haveContext = true;
                expect("{");
                while (!take("}")) field(context);
            } else if (take("actions")) {
                String type = name();
                var set = new LinkedHashSet<String>();
                if (actions.put(type,set) != null) throw error("duplicate actions for " + type);
                expect("{");
                do {
                    if (!set.add(name())) throw error("duplicate action");
                } while (!take("}"));
            } else if (take("tenant")) declarations.add(new String[]{"tenant",name()});
            else if (take("limit")) declarations.add(new String[]{"limit",name()});
            else if (take("prepare")) {
                String type = name();
                expect(":");
                declarations.add(new String[]{"prepare",type + ":" + name(),name(),name()});
            } else if (take("derive")) {
                String type = name(), relation = name(), target = name();
                derive(type,relation,target,take("from") ? name() : null);
            } else throw error("expected schema declaration");
        }
        while (!peek().isEmpty()) {
            if (take("role")) role();
            else if (take("policy")) policy();
            else throw error("expected role or policy");
        }
    }

    private void entity(boolean resource) {
        String type = name();
        if (principals.containsKey(type) || resources.containsKey(type))
            throw error("duplicate entity " + type);
        var fields = new LinkedHashMap<String,String>();
        (resource ? resources : principals).put(type,fields);
        expect("{");
        var sections = new HashSet<String>();
        while (!take("}")) {
            if (!resource || peek().isEmpty() || !tokens.get(pos + 1).text.equals("{")) {
                field(fields);
                continue;
            }
            String section = name();
            if (!sections.add(section)) throw error("duplicate " + section);
            expect("{");
            switch (section) {
                case "relations" -> {
                    while (!take("}")) {
                        var words = new ArrayList<>(List.of("relation",type,name()));
                        expect(":");
                        do {
                            String subject = name();
                            if (take(".")) subject += "#" + name();
                            words.add(subject);
                        } while (take("|"));
                        declarations.add(words.toArray(String[]::new));
                    }
                }
                case "computed" -> {
                    while (!take("}")) declarations.add(new String[]{"computed",type,name()});
                }
                case "permissions" -> {
                    while (!take("}")) {
                        String relation = name();
                        declarations.add(new String[]{"computed",type,relation});
                        permissions.add(new Engine.Key(type,relation));
                        expect(":");
                        do {
                            String target = name();
                            if (take(".")) derive(type,relation,name(),target);
                            else derive(type,relation,target,null);
                        } while (peek().equals("or") && !tokens.get(pos+1).text.equals(":") && take("or"));
                    }
                }
                default -> throw error("expected relations, permissions or computed");
            }
        }
    }

    private void derive(String type, String relation, String target, String parent) {
        derivations.add(parent == null ? new String[]{"derive",type,relation,target}
            : new String[]{"derive",type,relation,target,"from",parent});
    }

    private void field(Map<String,String> fields) {
        String key = name();
        if (key.equals("__role") || fields.containsKey(key)) throw error("reserved or duplicate field " + key);
        expect(":");
        String type = switch (name()) {
            case "String" -> "string";
            case "Integer" -> "int";
            case "Boolean" -> "bool";
            case "DateTime" -> "time";
            case "Decimal" -> "decimal";
            default -> throw error("unknown field type");
        };
        fields.put(key,type);
    }

    private void role() {
        int line = tokens.get(pos).line;
        String id = name();
        expect("{");
        String parent = take("inherits") ? name() : null;
        var grants = new LinkedHashSet<Engine.Key>();
        if (take("permissions")) {
            expect("{");
            while (!take("}")) {
                String resource = name();
                expect(":");
                expect("[");
                do {
                    if (!grants.add(new Engine.Key(resource,name()))) throw error("duplicate role grant");
                } while (take(","));
                expect("]");
            }
        }
        expect("}");
        var role = new Role(id,parent,List.copyOf(grants),line);
        if (roles.put(id,role) != null) throw error("duplicate role " + id);
    }

    private String scope() { return take("*") ? "*" : name(); }

    private void policy() {
        int line = tokens.get(pos).line;
        String id = name();
        if (id.startsWith("perm_") || id.startsWith("role_") || !ids.add(id))
            throw error("reserved or duplicate policy " + id);
        expect("{");
        String effect = name();
        if (!effect.equals("permit") && !effect.equals("forbid")) throw error("expected permit or forbid");
        String principal = scope();
        expect("to");
        String action = scope();
        expect("on");
        String resource = scope();
        List<Engine.Test> tests = new ArrayList<>();
        if (take("when")) {
            expect("{");
            tests.add(condition());
            while (!take("}")) {
                if (take("or")) tests.add(new Engine.Test(null,"or",null));
                else expect("and");
                tests.add(condition());
            }
        }
        expect("}");
        policies.add(new Policy(principal,new Engine.Rule(effect,id,action,resource,tests),line));
    }

    private String operand() {
        String part = name();
        if (take(".")) {
            String key = name();
            if (key.equals("__role")) throw error("reserved field");
            return part + "." + key;
        }
        if (take(":")) return part + ":" + name();
        return part;
    }

    private Engine.Test condition() {
        String left = operand();
        if (!Engine.field(left)) throw error("expected field");
        if (left.equals("principal") && peek().equals("in") && tokens.get(pos+1).text.equals("resource")) {
            expect("in");
            expect("resource");
            expect(".");
            return new Engine.Test(null,"rel",name());
        }
        String op = peek();
        if (op.equals("in") || op.equals("notin")) {
            pos++;
            expect("[");
            StringJoiner items = new StringJoiner(",");
            do { items.add(operand()); } while (take(","));
            expect("]");
            return new Engine.Test(left,op,items.toString());
        }
        if (Set.of("==","!=","<","<=",">",">=").contains(op)) {
            pos++;
            return new Engine.Test(left,op,operand());
        }
        return new Engine.Test(left,"boolean","true");
    }

    private Map<String,Set<String>> expandRoles(List<Policy> grants) {
        if (roles.isEmpty()) return Map.of();
        var eligible = new LinkedHashSet<String>();
        principals.forEach((type,fields) -> {
            if (fields.containsKey("role")) {
                if (!fields.get("role").equals("string")) throw error("principal.role must be String");
                eligible.add(type);
            }
        });
        if (eligible.isEmpty()) eligible.add("*");

        // A senior role is included in each ancestor's direct grants. Resolve
        // parents during compilation so requests never recurse through roles.
        Map<String,Set<String>> members = new HashMap<>();
        for (var role : roles.values()) {
            var seen = new HashSet<String>();
            for (Role r = role; r != null; r = roles.get(r.parent)) {
                if (!seen.add(r.name)) throw error("role cycle involving " + r.name);
                if (r.parent != null && !roles.containsKey(r.parent)) throw error("unknown role " + r.parent);
                if (!r.grants.isEmpty())
                    members.computeIfAbsent(r.name,k -> new HashSet<>()).add(role.name);
            }
        }
        for (var role : roles.values()) for (var grant : role.grants) {
            String type = grant.object(), action = grant.relation();
            if (!actions.getOrDefault(type,Set.of()).contains(action))
                throw error("unknown role grant " + type + "." + action);
            var test = new Engine.Test(null,"role",role.name);
            String id = "role_" + role.name + "_" + type + "_" + action;
            if (!ids.add(id)) throw error("ambiguous role grant " + id);
            var rule = new Engine.Rule("permit",id,action,type,List.of(test));
            for (String principal : eligible) grants.add(new Policy(principal,rule,role.line));
        }
        members.replaceAll((role,set) -> Set.copyOf(set));
        return members;
    }

    private Engine lower() {
        var grants = new ArrayList<Policy>();
        for (var permission : permissions) {
            String type = permission.object(), action = permission.relation();
            actions.computeIfAbsent(type,k -> new LinkedHashSet<>()).add(action);
            String id = "perm_" + type + "_" + action;
            if (!ids.add(id)) throw error("ambiguous permission " + id);
            var test = new Engine.Test(null,"rel",action);
            grants.add(new Policy("*",new Engine.Rule("permit",id,action,type,List.of(test)),0));
        }
        if (principals.isEmpty() || actions.isEmpty() || !resources.keySet().containsAll(actions.keySet()))
            throw error("expected principals and actions on declared resources");
        if ((long)principals.size() * actions.size() > 256)
            throw error("more than 256 principal/resource pairs");
        for (var w : declarations) {
            if (w[0].equals("prepare") && !actions.containsKey(w[1].split(":",2)[0]))
                throw error("preparation requires an addressable resource");
            if (w[0].equals("relation")) {
                for (int i = 3; i < w.length; i++) {
                    String type = w[i].split("#",2)[0];
                    if (!principals.containsKey(type) && !resources.containsKey(type))
                        throw error("unknown relation subject type " + type);
                }
            }
        }
        var members = expandRoles(grants);
        grants.addAll(policies);
        Engine engine = Engine.blockGraph(declarations,derivations,members);
        Set<String> used = new HashSet<>();
        principals.forEach((principal,principalFields) -> actions.forEach((resource,verbs) -> {
            var fields = new LinkedHashMap<String,String>();
            context.forEach((k,v) -> fields.put("context." + k,v));
            principalFields.forEach((k,v) -> fields.put("principal." + k,v));
            resources.get(resource).forEach((k,v) -> fields.put("resource." + k,v));
            var selected = new ArrayList<Policy>();
            for (var grant : grants) {
                Engine.Rule r = grant.rule;
                if (!(grant.principal.equals("*") || grant.principal.equals(principal))) continue;
                if (!(r.kind().equals("*") || r.kind().equals(resource))) continue;
                if (!(r.action().equals("*") || verbs.contains(r.action()))) continue;
                used.add(r.id());
                selected.add(grant);
            }
            engine.addScope(principal,resource,verbs,fields,selected);
        }));
        for (var policy : policies)
            if (!used.contains(policy.rule.id()))
                throw new IllegalArgumentException("unknown scope on line " + policy.line);
        return engine;
    }
}
