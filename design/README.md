# Relgate design system

Use [tokens.json](tokens.json) for tooling and [tokens.css](tokens.css) for web surfaces. Keep the two color themes in sync. The default is white with ink text and yellow panels. Set `data-theme="dark"` for night mode. Use the [original mark and banner](../docs/assets) without changing their geometry. The bundled DejaVu Sans and Mono faces are covered by the [font license](fonts/LICENSE).

- Keep the order principal, action, resource, decision on narrow screens. Use 24px gutters on desktop and 16px on phones. Keep long policies on one line with local scrolling.
- Draw relationships as straight traces with 45° bends. Reserve rings for attributes and decorative art outside policy diagrams.
- Keep rule matches neutral. Label final decisions Allow on yellow or Deny on ink. Reserve red for input errors. Show the decision immediately. Respect reduced motion.
- Use account IDs and real examples. Do not put a real customer's grants or traces in documentation.
- Run `make playground` to embed the assets for offline use. Run `python3 bench/charts.py` after updating measurements. Retain the zero baseline, units, labels and bottom-up animation. Compare the output with the linked data tables.

Before shipping, test both themes, keyboard focus, 375px and 1280px layouts, blocked and malformed requests, and an offline reload.
