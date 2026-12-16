"""Generate the README charts from committed CSVs using only Python's standard library."""
import csv
from collections import defaultdict
from decimal import Decimal
from math import log10
from pathlib import Path
from statistics import median

HERE = Path(__file__).resolve().parent
ASSETS = HERE.parent / "docs" / "assets"
WHITE, MUTED = "#f3f8ff", "#bdd0e3"
BLUE, GREEN, GOLD = "#7ec2ff", "#60edc8", "#ffc583"


def label(x, y, value, size=16, color=WHITE, anchor="start", weight=400):
    return (f'<text x="{x}" y="{y}" text-anchor="{anchor}" font-size="{size}" '
            f'font-weight="{weight}" fill="{color}">{value}</text>')


def chart(name, title, subtitle, headings, rows, ticks, width):
    """Draw one dot per observation with a shared log axis across all columns."""
    height = 147 + len(rows) * 40
    col = 690 // len(headings)
    svg = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="880" height="{height}" '
        f'viewBox="0 0 880 {height}" role="img" aria-labelledby="title desc">',
        f'<title id="title">{title}</title>',
        f'<desc id="desc">{subtitle}. Logarithmic scale in microseconds. Lower is faster.</desc>',
        f'<rect width="880" height="{height}" rx="18" fill="#0d1d32"/>',
        '<g font-family="DejaVu Sans, sans-serif">',
        label(24, 37, title, 23, weight=700),
        label(24, 64, subtitle, 15, MUTED),
        label(854, 36, "Lower is faster", 15, GREEN, "end", 700),
        label(854, 64, "µs · log scale", 15, MUTED, "end"),
    ]
    for i, (engine, color, values) in enumerate(rows):
        y = 150 + 40 * i
        if i % 2 == 0:
            svg.append(f'<rect x="12" y="{y-19}" width="856" height="38" rx="6" fill="#162b43"/>')
        svg.append(label(24, y+5, engine, 16, color, weight=700))

    for j, heading in enumerate(headings):
        x = 186 + j * col
        svg.append(label(x, 99, heading, 17, weight=700))
        for k, tick in enumerate(ticks):
            pos = x + k * width // (len(ticks)-1)
            svg.append(label(pos, 122, f"{tick // 1000}k" if tick >= 1000 else tick, 12, MUTED, "middle"))
            svg.append(f'<path d="M{pos} 130V{height-18}" stroke="#39506a"/>')
        for i, (_, color, values) in enumerate(rows):
            value = values[j]
            if not ticks[0] <= value <= ticks[-1]:
                raise ValueError(f"{value} outside chart scale")
            offset = width * log10(float(value) / ticks[0]) / (len(ticks)-1)
            y = 150 + 40 * i
            svg.append(f'<circle cx="{x+offset:.2f}" cy="{y}" r="6" fill="{color}"/>')
            svg.append(label(x+col-23, y+5, f"{value:.3f}", 16, WHITE, "end"))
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
        rows.append((engine, {"Relgate": BLUE, "Prepared": GREEN}.get(engine.split()[0], GOLD), values))
    chart("checks", "Authorization checks", "Median of nine batch means per check",
          ["Direct", "One group", "50 groups"], rows, [0.1, 1, 10, 100, 1000], 124)


def updates():
    with (HERE / "churn.csv").open() as f:
        data = {(r["engine"], r["mode"], r["operation"]): Decimal(r["p50_ns"]) / 1000
                for r in csv.DictReader(f) if r["shape"] == "wide"}
    rows = []
    for runtime in ("Rust", "Go", "JVM"):
        for mode, prefix, color in [("walk", "Relgate", BLUE), ("prepared", "Prepared", GREEN)]:
            values = [data[runtime, mode, op] for op in ("check", "update")]
            rows.append((f"{prefix} {runtime}", color, values))
    chart("updates", "Reads and writes on a wide graph", "1 million tuples · 10,000 direct viewers",
          ["Median check", "Median update"], rows, [0.1, 1, 10, 100, 1000, 10000], 218)


if __name__ == "__main__":
    comparison()
    updates()
