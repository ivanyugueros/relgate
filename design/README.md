# Relgate design system

## Offline gallery

Run `make design` from the repository root with Go 1.24+, Python 3, Node.js and npm. The build downloads locked dependencies and produces `build/design.html`. Open that file offline or download it from the verified GitHub Actions artifact. The live example runs the Go engine compiled to WebAssembly. The 17 component samples below it illustrate UI states.

The [combined policy](../examples/combined.rg) checks a reviewer role (RBAC), membership inherited through a group and folder (ReBAC), and verified MFA (ABAC). Try these requests with the reviewer and MFA switches on.

| Principal | Expected decision for reading `doc:plan` |
| --- | --- |
| `user:1042` | Allow through the Staff group. Turn either switch off to see which condition fails. |
| `user:2087` | Deny because the block overrides editor access. |
| `user:3901` | Deny because the account has no relationship to the document. |

The switches simulate trusted attributes for demonstration only. In an application the server supplies those values. See the [security guidance](../SECURITY.md).

Run `node design/smoke.cjs` after the build to check both themes, keyboard tabs, live decisions and the component samples with networking disabled. Set `CHROME_BIN` to the browser executable if Chrome is outside `/usr/bin/google-chrome`.

## Component library

Load [tokens.css](tokens.css) and [bundle.css](components/bundle.css), then React 18 and [bundle.js](components/bundle.js). The script exports `window.Relgate`. Use React DOM to mount the components. Each directory has a usage note and a preview fragment that the gallery runs with these dependencies. The [TypeScript declarations](components/index.d.ts) use React types.

| Group | Components |
| --- | --- |
| Brand | [Cover](components/Cover) · [Logo](components/Logo) · [Icon](components/Icon) · [TraceBand](components/TraceBand) |
| Navigation | [SiteHeader](components/SiteHeader) · [Tabs](components/Tabs) |
| Controls | [Button](components/Button) · [Field](components/Field) · [Switch](components/Switch) · [Callout](components/Callout) |
| Language | [PolicyCode](components/PolicyCode) · [TestChip](components/TestChip) · [TupleTable](components/TupleTable) |
| Decisions | [RequestPanel](components/RequestPanel) · [RelationGraph](components/RelationGraph) · [Decision](components/Decision) · [RuleTrace](components/RuleTrace) |

## Assets and guidelines

[21 SVG icons](icons/) · [Circuit artwork](assets/Circuit%20art/) · [Logo](../docs/assets/relgate.svg) · [Banner](../docs/assets/banner.svg)

[Principles](principles.md) · [Logo usage](logo.md) · [Iconography](icons.md) · [Diagrams](diagrams.md) · [Policy syntax](code.md) · [Motion](motion.md) · [Voice](voice.md)

## Implementation notes

Use [tokens.json](tokens.json) for tooling and [tokens.css](tokens.css) for web surfaces. Keep the two color themes in sync. The default is white with ink text and yellow panels. Set `data-theme="dark"` for night mode. Use the [original mark and banner](../docs/assets) without changing their geometry. The bundled DejaVu Sans and Mono faces are covered by the [font license](fonts/LICENSE).

- Keep the order principal, action, resource, decision on narrow screens. Use 24px gutters on desktop and 16px on phones. Keep long policies on one line with local scrolling.
- Draw relationships as straight traces with 45° bends. Reserve rings for attributes and decorative art outside policy diagrams.
- Keep rule matches neutral. Label final decisions Allow on yellow or Deny on ink. Reserve red for input errors. Show the decision immediately. Respect reduced motion.
- Use account IDs and real examples. Do not put a real customer's grants or traces in documentation.
- Run `make playground` to embed the assets for offline use. Run `python3 bench/charts.py` after updating measurements. Retain the zero baseline, units, labels and bottom-up animation. Compare the output with the linked data tables.

Before shipping, test both themes, keyboard focus, 375px and 1280px layouts, blocked and malformed requests, and an offline reload.

## Roadmap

![Eight completed phases on white and five 1.0 workstreams on yellow. Checked nodes indicate completed work and open nodes indicate pending work.](assets/roadmap.svg)

The [project README](../README.md#roadmap) uses this [roadmap SVG](assets/roadmap.svg). Use the same asset in documentation and presentations. Keep the milestone names and order aligned with the [full roadmap](../ROADMAP.md).

- **On main** lists merged phases in numerical order. Use checked yellow nodes on white.
- **Toward 1.0** lists workstreams in priority order. Use open white nodes on yellow until the evidence is recorded, then add a check. A priority implies no release date.
- Use ink text and 2px traces. Keep the 45° bends and dot pattern clear of labels. Preserve the white and yellow backgrounds in both themes.
- Keep a text equivalent beside the graphic so readers can follow the roadmap on narrow screens and with assistive technology.

When a milestone changes, update the SVG, its description and the README text together. Check the image at 375px and its full 880px width.
