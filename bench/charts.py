"""Generate the README charts from committed CSVs using only Python's standard library."""
import csv
from collections import defaultdict
from decimal import Decimal
from math import log10
from pathlib import Path
from statistics import median

HERE = Path(__file__).resolve().parent
ASSETS = HERE.parent / "docs" / "assets"
INK, MUTED = "#161616", "#515151"
YELLOW = "#ffda00"


def label(x, y, value, size=16, color=INK, anchor="start", weight=400):
    return (f'<text x="{x}" y="{y}" text-anchor="{anchor}" font-size="{size}" '
            f'font-weight="{weight}" fill="{color}">{value}</text>')


RUNTIMES = ("Rust", "Go", "JVM")
STYLES = {
    "Prepared": ("#c39600", "", YELLOW),
    "On demand": (INK, "", INK),
    "Cedar": ("#535353", "9 5", "#fff"),
    "OpenFGA": ("#737373", "3 5", "#fff"),
    "Check": ("#c39600", "", YELLOW),
    "Update": (INK, "", INK),
}


def line(series, points):
    stroke, dash, _ = STYLES[series]
    coords = " ".join(f"{x},{y:.2f}" for x, y in points)
    pattern = f' stroke-dasharray="{dash}"' if dash else ""
    return (f'<polyline points="{coords}" fill="none" stroke="{stroke}" '
            f'stroke-width="3" stroke-linejoin="round"{pattern}/>')


def marker(series, x, y):
    _, dash, fill = STYLES[series]
    if dash:
        return (f'<rect x="{x-4}" y="{y-4:.2f}" width="8" height="8" '
                f'fill="{fill}" stroke="{INK}" stroke-width="1.6"/>')
    return (f'<circle cx="{x}" cy="{y:.2f}" r="5" fill="{fill}" '
            f'stroke="{INK}" stroke-width="1.5"/>')


def chart(name, title, subtitle, headings, panels, decades):
    """Use a shared vertical log scale and equally spaced categorical scenarios."""
    series = list(panels[0])
    height = 406 + 26 * len(series)
    svg = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="880" height="{height}" '
        f'viewBox="0 0 880 {height}" role="img" aria-labelledby="title desc">',
        f'<title id="title">{title}</title>',
        f'<desc id="desc">{subtitle}. Logarithmic scale in microseconds. Lower is faster.</desc>',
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
        label(854, 64, "µs · log scale", 15, MUTED, "end"),
    ]
    for k in range(decades + 1):
        tick = 10 ** (k - 1)
        y = 344 - 220 * k / decades
        svg.append(label(90, y+5, f"{tick:,}", 14, MUTED, "end"))
        svg.append(f'<path d="M100 {y}H855" stroke="#deded9"/>')

    for i, key in enumerate(series):
        y = 408 + 26 * i
        svg.append(line(key, [(10, y), (36, y)]))
        svg.append(marker(key, 23, y))
        svg.append(label(43, y+5, key, 13, weight=700))

    for j, (runtime, panel) in enumerate(zip(RUNTIMES, panels)):
        center = 245 + j * 246
        xs = [center-76 + 152*i//(len(headings)-1) for i in range(len(headings))]
        svg.append(label(center, 105, runtime, 18, anchor="middle", weight=700))
        if j:
            svg.append(f'<path d="M{center-123} 89V{height-10}" stroke="#deded9"/>')
        for x, heading in zip(xs, headings):
            svg.append(label(x, 372, heading, 13, anchor="middle", weight=700))
        for i, (key, values) in enumerate(panel.items()):
            points = []
            for x, value in zip(xs, values):
                y = 344 - 220 * (log10(value) + 1) / decades
                if not 124 <= y <= 344:
                    raise ValueError(f"{value} outside chart scale")
                points.append((x, y))
                svg.append(label(x, 413+26*i, f"{value:.3f}", 13, anchor="middle"))
            svg.append(line(key, points))
            svg.extend(marker(key, x, y) for x, y in points)
    svg.append('<path d="M14 386H856" stroke="#bbb"/>')
    svg.append('</g>\n</svg>')
    (ASSETS / f"{name}.svg").write_text("\n".join(svg)+"\n", encoding="utf-8")


def comparison():
    batches = defaultdict(list)
    with (HERE / "results.csv").open() as f:
        for row in csv.DictReader(f):
            batches[row["engine"], row["scenario"]].append(Decimal(row["ns_per_check"]) / 1000)
    def times(engine):
        values = []
        for case in ("direct", "group", "deep"):
            samples = batches[engine, case]
            if len(samples) != 9:
                raise ValueError(f"Expected nine batches for {engine} {case}")
            values.append(median(samples))
        return values

    panels = [{
        "On demand": times(f"Relgate {runtime}"),
        "Prepared": times(f"Prepared {runtime}"),
        "Cedar": times("Cedar"),
        "OpenFGA": times("OpenFGA"),
    } for runtime in RUNTIMES]
    chart("checks", "Authorization checks", "Median of nine batch means per check",
          ["Direct", "1 group", "50 groups"], panels, 4)


def updates():
    with (HERE / "churn.csv").open() as f:
        data = {(r["engine"], r["mode"], r["operation"]): Decimal(r["p50_ns"]) / 1000
                for r in csv.DictReader(f) if r["shape"] == "wide"}
    panels = [{
        op.title(): [data[runtime, mode, op] for mode in ("walk", "prepared")]
        for op in ("check", "update")
    } for runtime in RUNTIMES]
    chart("updates", "Reads and writes on a wide graph", "1 million tuples · 10,000 direct viewers",
          ["On demand", "Prepared"], panels, 5)


if __name__ == "__main__":
    comparison()
    updates()
