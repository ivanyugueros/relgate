"""Render median trial percentiles with the common README chart renderer."""
import csv
from decimal import Decimal
from pathlib import Path
from statistics import median
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
import charts


def panel(title, engines, rows):
    bars = []
    for engine in engines:
        for percentile in ("p50", "p95", "p99"):
            values = [Decimal(r[percentile + "_ns"]) / 1000 for r in rows if r["engine"] == engine]
            if len(values) != 5:
                raise ValueError(f"Expected five trials for {engine}")
            bars.append((engine.split()[-1], percentile, median(values)))
    peak = max(value for _, _, value in bars)
    step = 10 ** max(0, peak.adjusted() - 1)
    maximum = (int(peak * Decimal("1.15") / step) + 1) * step
    return title, maximum, bars


if __name__ == "__main__":
    with (HERE / "results.csv").open() as f:
        rows = list(csv.DictReader(f))
    charts.ASSETS = HERE
    charts.COLORS.update(p50=charts.YELLOW, p95="url(#stripe)", p99=charts.INK)
    charts.chart(
        "latency", "Read authorization latency",
        "1,024 documents · 4,096 checks per trial · median of 5 trials",
        [
            panel("Relgate · compiled grants", ["Relgate Rust", "Relgate Go"], rows),
            panel("OpenFGA · local resolver", ["OpenFGA memory", "OpenFGA SQLite"], rows),
            panel("Cedar · 2,048 scoped policies", ["Cedar"], rows),
        ],
    )
