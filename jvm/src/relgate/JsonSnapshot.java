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
            require(p.nextToken() == null && doc.fields("version","[]rules","[]derivations","[]tuples")
                    && doc.words.get("version").equals("1"), "invalid snapshot or version");
            return doc.lower();
        } catch (IOException e) {
            throw new IllegalArgumentException("invalid JSON", e);
        }
    }

    private Engine lower() {
        var policy = new StringBuilder();
        var tuples = new StringBuilder();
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
                policy.append(join);
                join = " and ";
                var t = c.words;
                if (c.fields("relation")) policy.append("rel ").append(t.get("relation"));
                else {
                    require(c.fields("left","op","right") && Engine.field(t.get("left")), "invalid condition");
                    policy.append(t.get("left")).append(' ').append(t.get("op")).append(' ').append(t.get("right"));
                }
            }
            policy.append('\n');
        }
        for (var t : lists.get("tuples")) {
            require(t.fields("user","relation","object"), "invalid tuple");
            tuples.append(t.words.get("user")).append(' ').append(t.words.get("relation"))
                .append(' ').append(t.words.get("object")).append('\n');
        }
        return Engine.compile(policy.toString(), tuples.toString());
    }
}
