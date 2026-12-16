Relgate is one authorization policy for Rust, Go, Java and Kotlin. A single rule can combine relationships, resource attributes and request context, and an engine inside your process gives one decision. The design shows that work as a circuit: facts travel along traces and arrive at an answer.

## The idea: traces and nodes

Everything visual comes from four shapes already in the logo.

| Shape | Means | In a policy | Where it appears |
| --- | --- | --- | --- |
| Trace | A relationship that connects two things | `rel viewer` | Graphs, the circuit art, the line of the R |
| Open node | An attribute or a point of context that gets read | `context.mfa == true` | Graph rings, condition lists, the foot of the R |
| Yellow field | The place where facts meet | A rule | The logo tile, RequestPanel, the art |
| Cut corner | A decision has been made here | Allow, Deny | Tile, Allow and Deny icons, selected tab |

In relationship graphs, keep these meanings fixed: a line is always a relationship, a ring is always an attribute. Circuit art may use both freely, because it stands apart from any policy.

## Color

Yellow, white and near-black do all the work.

- **White first.** Start on `ground`. Bring in `yellow` as one large field that bleeds off an edge, not as many small accents.
- **Yellow is a surface, not a text color.** Text and icons on it are `on-yellow`. White on yellow (`on-yellow-trace`) is for decorative traces only. For yellow-family text on white, use `accent-text`.
- **Allow is yellow, Deny is ink.** They are the two strongest fills, so they differ by lightness and work for color-blind readers. Always include the word.
- **`error` is red and rare.** Use it only for invalid input or a malformed policy. A Deny is a correct answer, not an error.
- **Night theme.** `ground` becomes near-black and Deny becomes white. The yellow never changes.

Marketing pages run at roughly 70% white, 20% yellow and 10% ink. Product screens use less yellow: the header rule, one primary button, the request panel and Allow.

## Circuit art

The look is early-2000s vector technology: flat color, hard edges, lines that travel.

- Lines run straight and bend only at 45 degrees. Never use curves.
- Use three weights: `stroke-light` white on yellow, `stroke-trace` ink, `stroke-bold` yellow on white.
- A trace starts at an edge of the layout or a yellow field and ends in a ring or a solid dot.
- Keep neighbouring traces parallel through the bend.
- A faint dot grid may sit on a yellow field. Use no gradients, glow, blur or shadow.
- Anchor the art in opposite corners, top left and bottom right, and leave the middle clear for words.

## Type

- **DejaVu Sans** sets everything people read, and it is the face of the logo. Headings are Bold with tight tracking.
- **DejaVu Sans Mono** sets policies, tuples, entities and attributes.
- Use one `display` per page, sentence case everywhere, and nothing smaller than `caption`.
- The face is wide. Give it room, and cut words before shrinking the type.

## Shape

- Yellow fields have square corners, or two cut corners: top left and bottom right, as on the tile.
- Nodes, buttons, inputs and decisions use `radius-sm`. Code blocks and cards use `radius-md`.
- Separate with borders, not shadows. Control edges use `line-strong` or `ink`; `line` is for dividers.
- Focus is a solid 2px `focus` ring, offset 2px. On yellow it is `on-yellow`.

## Layout

- Content is up to 1200px wide, with 24px gutters (16px on phones).
- Separate page sections with `space-20`, blocks with `space-12` and cards with `space-8`.
- Read left to right, in the engine's own order: principal, action, resource, decision.
- On phones, stack in that order. Let policies, tables and graphs scroll inside their own box.

## Surfaces

| Surface | Yellow | Must include |
| --- | --- | --- |
| Repository and docs | The banner, then white | A real policy beside each explanation |
| Website | `traces-wide` or a corner piece on the first screen | Logo, one `display` line, one primary button |
| Playground | RequestPanel and Allow | PolicyCode, RuleTrace |
| Editor | Syntax tokens only | Bold keywords, underlined relations |
| Terminal | Allow only | The word allow or deny, and the rule IDs |
| Slides and social | One corner piece or a full yellow ground | Logo tile and one idea |
