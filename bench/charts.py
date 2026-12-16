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


def chart(name, title, subtitle, headings, rows, ticks, width):
    """Draw one marker per observation with a shared log axis across all columns."""
    height = 147 + len(rows) * 40
    col = 690 // len(headings)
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
    for i, (engine, mode, values) in enumerate(rows):
        y = 150 + 40 * i
        if mode == "prepared":
            svg.append(f'<rect x="12" y="{y-19}" width="856" height="38" fill="#fff8c9"/>')
            svg.append(f'<rect x="12" y="{y-19}" width="6" height="38" fill="{YELLOW}"/>')
        elif i % 2 == 0:
            svg.append(f'<rect x="12" y="{y-19}" width="856" height="38" fill="#f4f4f2"/>')
        svg.append(label(24, y+5, engine, 16, INK, weight=700))

    for j, heading in enumerate(headings):
        x = 186 + j * col
        svg.append(label(x, 99, heading, 17, weight=700))
        for k, tick in enumerate(ticks):
            pos = x + k * width // (len(ticks)-1)
            svg.append(label(pos, 122, f"{tick // 1000}k" if tick >= 1000 else tick, 12, MUTED, "middle"))
            svg.append(f'<path d="M{pos} 130V{height-18}" stroke="#cecec8"/>')
        for i, (_, mode, values) in enumerate(rows):
            value = values[j]
            if not ticks[0] <= value <= ticks[-1]:
                raise ValueError(f"{value} outside chart scale")
            offset = width * log10(float(value) / ticks[0]) / (len(ticks)-1)
            y = 150 + 40 * i
            pos = x + offset
            if mode == "external":
                svg.append(f'<rect x="{pos-5:.2f}" y="{y-5}" width="10" height="10" '
                           f'fill="white" stroke="{INK}" stroke-width="2"/>')
            else:
                fill = YELLOW if mode == "prepared" else INK
                svg.append(f'<circle cx="{pos:.2f}" cy="{y}" r="6" fill="{fill}" '
                           f'stroke="{INK}" stroke-width="2"/>')
            svg.append(label(x+col-23, y+5, f"{value:.3f}", 16, INK, "end"))
    svg.append('</g>\n</svg>')
    (ASSETS / f"{name}.svg").write_text("\n".join(svg)+"\n", encoding="utf-8")


def comparison():
    batches = defaultdict(list)
    with (HERE / "results.csv").open() as f:
        for row in csv.DictReader(f):
            batches[row["engine"], row["scenario"]].append(Decimal(row["ns_per_check"]) / 1000)
    rows = []
    for engine in ("Relgate Rust", "Relgate Go", "Relgate JVM", "Prepared Rust",
                   "Prepared Go", "Prepared JVM", "Cedar", "OpenFGA"):
        values = []
        for case in ("direct", "group", "deep"):
            samples = batches[engine, case]
            if len(samples) != 9:
                raise ValueError(f"Expected nine batches for {engine} {case}")
            values.append(median(samples))
        rows.append((engine, {"Relgate": "walk", "Prepared": "prepared"}.get(engine.split()[0], "external"), values))
    chart("checks", "Authorization checks", "Median of nine batch means per check",
          ["Direct", "One group", "50 groups"], rows, [0.1, 1, 10, 100, 1000], 124)


def updates():
    with (HERE / "churn.csv").open() as f:
        data = {(r["engine"], r["mode"], r["operation"]): Decimal(r["p50_ns"]) / 1000
                for r in csv.DictReader(f) if r["shape"] == "wide"}
    rows = []
    for runtime in ("Rust", "Go", "JVM"):
        for mode, prefix in [("walk", "Relgate"), ("prepared", "Prepared")]:
            values = [data[runtime, mode, op] for op in ("check", "update")]
            rows.append((f"{prefix} {runtime}", mode, values))
    chart("updates", "Reads and writes on a wide graph", "1 million tuples · 10,000 direct viewers",
          ["Median check", "Median update"], rows, [0.1, 1, 10, 100, 1000, 10000], 218)


if __name__ == "__main__":
    comparison()
    updates()
