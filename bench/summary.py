"""Summarize batch means. These are not individual request percentiles."""
import csv
from collections import defaultdict
from statistics import median
import sys

samples = defaultdict(dict)
with open(sys.argv[1], newline="") as file:
    for row in csv.DictReader(file):
        key = (row["engine"], row["scenario"])
        samples[key][int(row["round"])] = float(row["ns_per_check"])

print("Median ns/check [min, max] across 9 batches")
for engine in ["Relgate Rust", "Relgate Go", "Relgate JVM", "Prepared Rust", "Prepared Go", "Prepared JVM", "Cedar", "OpenFGA"]:
    print(f"{engine:15}", end="")
    for scenario in ["direct", "group", "deep"]:
        rounds = samples[engine, scenario]
        if set(rounds) != set(range(1, 10)):
            raise ValueError(f"Incomplete run for {engine} {scenario}")
        v = rounds.values()
        print(f"  {scenario} {median(v):,.1f} [{min(v):,.1f}, {max(v):,.1f}]", end="")
    print()
