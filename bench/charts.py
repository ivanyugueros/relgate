"""Generate the README charts from committed CSVs using only Python's standard library."""
import csv
import json
from collections import defaultdict
from decimal import Decimal
from pathlib import Path
from statistics import median

HERE = Path(__file__).resolve().parent
ASSETS = HERE.parent / "docs" / "assets"
TOKENS = json.loads((HERE.parent / "design/tokens.json").read_text())
DAY = {t["name"]: t["value"]["light"] if isinstance(t["value"], dict) else t["value"]
       for t in TOKENS["color"]["tokens"]}
INK, MUTED = DAY["ink"], DAY["ink-soft"]
YELLOW = DAY["yellow"]


def label(x, y, value, size=16, color=INK, anchor="start", weight=400):
    return (f'<text x="{x}" y="{y}" text-anchor="{anchor}" font-size="{size}" '
            f'font-weight="{weight}" fill="{color}">{value}</text>')


RUNTIMES = ("Rust", "Go", "JVM")
COLORS = {"Rebuild all": INK, "Selective": YELLOW, "On demand": INK, "Prepared": YELLOW, "Cedar": DAY["line-strong"], "OpenFGA": "url(#stripe)"}


def chart(name, title, subtitle, panels):
    """Draw zero-based linear panels. Keep the final heights without CSS support."""
    height = 126 + 226 * len(panels)
    svg = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="880" height="{height}" '
        f'viewBox="0 0 880 {height}" role="img" aria-labelledby="title desc">',
        f'<title id="title">{title}</title>',
        f'<desc id="desc">{subtitle}. Separate linear scales in microseconds, starting at zero. Lower is faster.</desc>',
        f'<rect width="880" height="{height}" fill="#fff"/>',
        '<path fill="#ffda00" d="M470 0H880V47H692L671 26H496Z"/>',
        '<path d="M494 0L511 17H623L646 40H667M518 0L527 9H629L652 32H657" '
        'stroke="#fff" stroke-width="3" fill="none"/>',
        '<path d="M543 0L567 24H613L643 54H684" stroke="#181818" stroke-width="2" fill="none"/>',
        '<circle cx="688" cy="54" r="4" stroke="#181818" stroke-width="2" fill="#fff"/>',
        '<path d="M24 76H856" stroke="#ddd"/>',
        '<g font-family="DejaVu Sans, sans-serif">',
        label(24, 37, title, 23, weight=700),
        label(24, 64, subtitle, 15, MUTED),
        label(854, 36, "Lower is faster", 15, INK, "end", 700),
        label(854, 64, "µs · linear scales", 15, MUTED, "end"),
    ]
    svg.extend([
        '<defs><pattern id="stripe" width="8" height="8" patternUnits="userSpaceOnUse">'
        '<rect width="8" height="8" fill="#ffda00"/>'
        '<path d="M-2 2L2-2M0 8L8 0M6 10L10 6" stroke="#262626" stroke-width="2"/>'
        '</pattern></defs>',
        '<style>@media (prefers-reduced-motion: no-preference) {'
        '.bars {transform-origin: 0 0; animation: rise 1s ease-out backwards}'
        '@keyframes rise {from {transform: scaleY(0)} to {transform: scaleY(1)}}}</style>',
    ])
    for i, key in enumerate(dict.fromkeys(key for _, _, bars in panels for _, key, _ in bars)):
        x = 26 + 166 * i
        svg.append(f'<rect x="{x}" y="91" width="18" height="15" fill="{COLORS[key]}"/>')
        svg.append(label(x+26, 104, key, 15, weight=700))

    for i, (heading, maximum, bars) in enumerate(panels):
        top = 168 + 226 * i
        base = top + 134
        svg.append(label(24, top-28, heading, 18, weight=700))
        svg.append(label(854, top-28, f"0–{maximum:,} µs", 14, MUTED, "end"))
        for k in range(3):
            y = base - k * 67
            tick = maximum * k / 2
            svg.append(label(76, y+5, f"{tick:,g}", 14, MUTED, "end"))
            color = DAY["line-strong"] if k == 0 else DAY["line"]
            svg.append(f'<path d="M88 {y}H854" stroke="{color}"/>')

        svg.append(f'<path d="M88 {base}V{top}m-5 6 5-6 5 6" fill="none" '
                   'stroke="#161616" stroke-width="1.5"/>')
        # Anchor the animation at the zero line in the panel's own coordinates.
        delay = (len(panels) - 1 - i) * 400
        svg.append(f'<g transform="translate(0 {base})">'
                   f'<g class="bars" style="animation-delay:{delay}ms">')
        labels = []
        for j, (caption, key, value) in enumerate(bars):
            if not 0 <= value <= maximum:
                raise ValueError(f"{value} outside chart scale")
            slot = 766 / len(bars)
            center = 88 + (j + 0.5) * slot
            if key in ("On demand", "Prepared", "Rebuild all", "Selective"):
                center = 88 + (2 * (j // 2) + 1) * slot
            x = center + {"On demand": -39, "Prepared": 39, "Rebuild all": -39, "Selective": 39}.get(key, 0)
            h = 134 * float(value) / maximum
            svg.append(f'<rect class="bar" x="{x-30:.2f}" y="{-h:.4f}" width="60" '
                       f'height="{h:.4f}" fill="{COLORS[key]}"/>')
            labels.append(label(f"{x:.2f}", f"{base-h-7:.2f}", f"{value:.3f}", 14,
                                anchor="middle", weight=700))
            if key not in ("Prepared", "Selective"):
                labels.append(label(f"{center:.2f}", base+22, caption, 15, anchor="middle", weight=700))
        svg.append('</g></g>')
        svg.extend(labels)
    svg.append('</g>\n</svg>')
    (ASSETS / f"{name}.svg").write_text("\n".join(svg)+"\n", encoding="utf-8")


def comparison():
    batches = defaultdict(list)
    with (HERE / "results.csv").open() as f:
        for row in csv.DictReader(f):
            batches[row["engine"], row["scenario"]].append(Decimal(row["ns_per_check"]) / 1000)

    def time(engine, case):
        samples = batches[engine, case]
        if len(samples) != 9:
            raise ValueError(f"Expected nine batches for {engine} {case}")
        return median(samples)

    cases = [("Direct", "direct", 2), ("One group", "group", 2), ("50 groups", "deep", 20)]
    panels = []
    for heading, case, maximum in cases:
        bars = []
        for runtime in RUNTIMES:
            bars.append((runtime, "On demand", time(f"Relgate {runtime}", case)))
            bars.append((runtime, "Prepared", time(f"Prepared {runtime}", case)))
        bars.append(("Cedar", "Cedar", time("Cedar", case)))
        panels.append((heading, maximum, bars))
    panels.append(("OpenFGA", 700, [
        (heading, "OpenFGA", time("OpenFGA", case)) for heading, case, _ in cases
    ]))
    chart("checks", "Authorization checks", "Median of nine batch means per check", panels)


def updates():
    with (HERE / "churn.csv").open() as f:
        data = {(r["engine"], r["mode"], r["operation"]): Decimal(r["p50_ns"]) / 1000
                for r in csv.DictReader(f) if r["shape"] == "wide"}
    panels = []
    for operation, maximum in [("check", 120), ("update", 1400)]:
        bars = []
        for runtime in RUNTIMES:
            for mode, key in [("walk", "On demand"), ("prepared", "Prepared")]:
                bars.append((runtime, key, data[runtime, mode, operation]))
        panels.append((f"Median {operation}", maximum, bars))
    chart("updates", "Reads and writes on a wide graph", "1 million tuples · 10,000 direct viewers", panels)


def invalidation():
    data = defaultdict(list)
    with (HERE / "invalidation.csv").open() as f:
        for row in csv.DictReader(f):
            if row["operation"] == "update":
                key = row["scenario"], row["engine"], row["version"]
                data[key].append(Decimal(row["p50_ns"]) / 1000)
    panels = []
    for scenario, heading in [("independent", "Only the narrow index depends on the group"),
                              ("shared", "Both indexes depend on the group")]:
        bars = []
        for runtime in RUNTIMES:
            for version, label in [("before", "Rebuild all"), ("after", "Selective")]:
                values = data[scenario, runtime, version]
                if len(values) != 3:
                    raise ValueError(f"Expected three trials for {scenario} {runtime} {version}")
                bars.append((runtime, label, median(values)))
        panels.append((heading, 1800, bars))
    chart("invalidation", "Median update latency", "1 million tuples · 2 prepared indexes · 3 trials", panels)


if __name__ == "__main__":
    comparison()
    updates()
    invalidation()
