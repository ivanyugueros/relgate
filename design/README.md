# Relgate design system

Use [tokens.json](tokens.json) for tooling and [tokens.css](tokens.css) for web surfaces. Keep the two color themes in sync. The default is white with ink text and yellow panels. Set `data-theme="dark"` for night mode. Use the [original mark and banner](../docs/assets) without changing their geometry. The bundled DejaVu Sans and Mono faces are covered by the [font license](fonts/LICENSE).

- Keep the order principal, action, resource, decision on narrow screens. Use 24px gutters on desktop and 16px on phones. Keep long policies on one line with local scrolling.
- Draw relationships as straight traces with 45° bends. Reserve rings for attributes and decorative art outside policy diagrams.
- Keep rule matches neutral. Label final decisions Allow on yellow or Deny on ink. Reserve red for input errors. Show the decision immediately. Respect reduced motion.
- Use account IDs and real examples. Do not put a real customer's grants or traces in documentation.
- Run `make playground` to embed the assets for offline use. Run `python3 bench/charts.py` after updating measurements. Retain the zero baseline, units, labels and bottom-up animation. Compare the output with the linked data tables.

Before shipping, test both themes, keyboard focus, 375px and 1280px layouts, blocked and malformed requests, and an offline reload.

## Roadmap

![Eight completed phases on white and five upcoming priorities on yellow. Checked nodes indicate completed work and open nodes indicate proposals.](assets/roadmap.svg)

The [project README](../README.md#roadmap) uses this [roadmap SVG](assets/roadmap.svg). Use the same asset in documentation and presentations. Keep the milestone names and order aligned with the [full roadmap](../ROADMAP.md).

- **On main** lists merged phases in numerical order. Use checked yellow nodes on white.
- **Up next** lists proposed work in priority order. Use open white nodes on yellow. A priority implies no release date.
- Use ink text and 2px traces. Keep the 45° bends and dot pattern clear of labels. Preserve the white and yellow backgrounds in both themes.
- Keep a text equivalent beside the graphic so readers can follow the roadmap on narrow screens and with assistive technology.

When a milestone changes, update the SVG, its description and the README text together. Check the image at 375px and its full 880px width.
