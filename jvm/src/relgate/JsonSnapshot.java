package relgate;

import com.fasterxml.jackson.core.*;
import java.io.IOException;
import java.util.*;

final class JsonSnapshot {
    private static final JsonFactory FACTORY = JsonFactory.builder()
        .enable(StreamReadFeature.STRICT_DUPLICATE_DETECTION).build();

    private final Map<String,String> words = new HashMap<>();
    private final Map<String,List<JsonSnapshot>> lists = new HashMap<>();

    private static void require(boolean valid, String message) {
        if (!valid) throw new IllegalArgumentException(message);
    }

    private JsonSnapshot(JsonParser p, int depth) throws IOException {
        require(depth <= 2 && p.currentToken() == JsonToken.START_OBJECT, "expected object");
        while (p.nextToken() != JsonToken.END_OBJECT) {
            require(p.currentToken() == JsonToken.FIELD_NAME, "expected key");
            String key = p.currentName();
            if (p.nextToken() == JsonToken.START_ARRAY) {
                var rows = new ArrayList<JsonSnapshot>();
                while (p.nextToken() != JsonToken.END_ARRAY)
                    rows.add(new JsonSnapshot(p, depth + 1));
                lists.put(key, rows);
            } else {
                require(p.currentToken() == JsonToken.VALUE_STRING, "expected string for " + key);
                String s = p.getText();
                require(!s.isEmpty() && s.chars().allMatch(c -> c >= 33 && c <= 126 && c != '/'),
                        "expected single token for " + key);
                words.put(key, s);
            }
        }
    }

    private boolean fields(String... keys) {
        if (keys.length != words.size() + lists.size()) return false;
        for (String k : keys)
            if (!(k.startsWith("[]") ? lists.containsKey(k.substring(2)) : words.containsKey(k)))
                return false;
        return true;
    }

    static Engine compile(String source) {
        try (JsonParser p = FACTORY.createParser(source)) {
            p.nextToken();
            JsonSnapshot doc = new JsonSnapshot(p, 0);
            if ("3".equals(doc.words.get("version"))) {
                require(p.nextToken() == null && doc.fields("version","[]tokens","[]tuples"),"invalid v3 snapshot");
                var text = new StringJoiner(" ");
                for (var t : doc.lists.get("tokens")) {
                    require(t.fields("value") && BlockPolicy.isLexeme(t.words.get("value")), "invalid block token");
                    text.add(t.words.get("value"));
                }
                String sourceText = text.toString();
                require(BlockPolicy.matches(sourceText),"expected block schema");
                return Engine.compile(sourceText,doc.tuples());
            }
            boolean typed = "2".equals(doc.words.get("version"));
            require(p.nextToken() == null && (typed
                ? doc.fields("version","[]declarations","[]rules","[]derivations","[]tuples")
                : "1".equals(doc.words.get("version")) && doc.fields("version","[]rules","[]derivations","[]tuples")),
                "invalid snapshot or version");
            return doc.lower(typed);
        } catch (IOException e) {
            throw new IllegalArgumentException("invalid JSON", e);
        }
    }

    private String declaration() {
        String kind = words.getOrDefault("kind", "");
        String[] keys = switch (kind) {
            case "schema" -> new String[]{"kind","principal","resource","actions"};
            case "relation" -> new String[]{"kind","type","name","subjects"};
            case "computed" -> new String[]{"kind","type","name"};
            case "field" -> new String[]{"kind","path","type"};
            case "tenant" -> new String[]{"kind","key"};
            case "limit" -> new String[]{"kind","max"};
            case "prepare" -> new String[]{"kind","object","relation","max"};
            default -> throw new IllegalArgumentException("unknown declaration");
        };
        require(fields(keys), "invalid declaration");
        var line = new StringJoiner(" ");
        for (String key : keys) {
            String value = words.get(key);
            if (key.equals("actions") || key.equals("subjects")) {
                for (String token : value.split(",", -1)) {
                    require(!token.isEmpty(), "empty list item");
                    line.add(token);
                }
            } else line.add(value);
        }
        return line.toString();
    }

    private Engine lower(boolean typed) {
        var policy = new StringBuilder();
        if (typed) {
            boolean schema = false;
            for (var d : lists.get("declarations")) {
                policy.append(d.declaration()).append('\n');
                schema |= "schema".equals(d.words.get("kind"));
            }
            require(schema, "missing schema");
        }
        for (var d : lists.get("derivations")) {
            require(d.fields("type","relation","target") || d.fields("type","relation","target","from"),
                    "invalid derivation");
            var w = d.words;
            policy.append("derive ").append(w.get("type")).append(' ').append(w.get("relation"))
                .append(' ').append(w.get("target"));
            if (w.containsKey("from")) policy.append(" from ").append(w.get("from"));
            policy.append('\n');
        }
        for (var r : lists.get("rules")) {
            var w = r.words;
            require(r.fields("effect","id","action","resource","[]when") &&
                    Set.of("permit","forbid").contains(w.get("effect")), "invalid rule");
            policy.append(w.get("effect")).append(' ').append(w.get("id")).append(' ')
                .append(w.get("action")).append(' ').append(w.get("resource"));
            String join = " when ";
            for (var c : r.lists.get("when")) {
                if (typed && c.fields("join") && "or".equals(c.words.get("join"))) {
                    require(join.equals(" and "), "misplaced separator");
                    join = " or ";
                    continue;
                }
                policy.append(join);
                join = " and ";
                var t = c.words;
                if (c.fields("relation")) policy.append("rel ").append(t.get("relation"));
                else {
                    require(c.fields("left","op","right") && Engine.field(t.get("left")), "invalid condition");
                    policy.append(t.get("left")).append(' ').append(t.get("op")).append(' ').append(t.get("right"));
                }
            }
            require(!join.equals(" or "), "trailing separator");
            policy.append('\n');
        }
        // Legacy snapshots must never change grammars during conversion.
        require(policy.indexOf("{") == -1, "unexpected block in legacy snapshot");
        return Engine.compile(policy.toString(),tuples());
    }

    private String tuples() {
        var tuples = new StringBuilder();
        for (var t : lists.get("tuples")) {
            require(t.fields("user","relation","object"), "invalid tuple");
            tuples.append(t.words.get("user")).append(' ').append(t.words.get("relation"))
                .append(' ').append(t.words.get("object")).append('\n');
        }
        return tuples.toString();
    }
}
