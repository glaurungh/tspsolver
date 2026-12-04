#!/usr/bin/env python3
"""plots.py — все фигуры из results/*.csv в results/figs/ (plan.md §9.2).

Подписи на русском (DejaVu Sans рисует кириллицу из коробки), 300 dpi.
M1: только E1; остальные фигуры добавляются вехами M2–M6.
"""

import csv
import sys
from collections import defaultdict
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt

ROOT = Path(__file__).resolve().parent.parent
RESULTS = ROOT / "results"
FIGS = RESULTS / "figs"


def plot_e1():
    """Log-log: время точных алгоритмов против n (план §9.2, фигура 1)."""
    by_algo = defaultdict(lambda: defaultdict(list))
    with open(RESULTS / "e1.csv", newline="") as f:
        for row in csv.DictReader(f):
            by_algo[row["algo"]][int(row["n"])].append(float(row["time_ms"]))

    fig, ax = plt.subplots(figsize=(7, 5))
    labels = {"bruteforce": "полный перебор (~n!)", "exact": "Held–Karp (~2ⁿ·n²)"}
    for algo in sorted(by_algo):
        data = by_algo[algo]
        ns = sorted(data)
        means = [sum(data[n]) / len(data[n]) for n in ns]
        ax.loglog(ns, means, marker="o", label=labels.get(algo, algo))

    ax.set_xlabel("число городов n")
    ax.set_ylabel("время, мс")
    ax.set_title("E1: «стена» точных алгоритмов")
    ax.grid(True, which="both", alpha=0.3)
    ax.legend()
    out = FIGS / "e1_wall.png"
    fig.savefig(out, dpi=300, bbox_inches="tight")
    plt.close(fig)
    print(f"→ {out}", file=sys.stderr)


def main():
    FIGS.mkdir(parents=True, exist_ok=True)
    if (RESULTS / "e1.csv").exists():
        plot_e1()
    else:
        print("e1: нет results/e1.csv — запустите `python runner.py e1`", file=sys.stderr)


if __name__ == "__main__":
    main()
