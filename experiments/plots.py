#!/usr/bin/env python3
"""plots.py — все фигуры из results/*.csv в results/figs/ (plan.md §9.2).

Подписи на русском (DejaVu Sans рисует кириллицу из коробки), 300 dpi.
Каждой фигуре — свой эксперимент: недостающие CSV пропускаются с записью
в stderr, готовые строятся все разом.
"""

import csv
import json
import sys
import warnings
from collections import defaultdict
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np

ROOT = Path(__file__).resolve().parent.parent
RESULTS = ROOT / "results"
FIGS = RESULTS / "figs"
DATA = ROOT / "data"

OPTIMA = {"eil51": 426, "berlin52": 7542, "kroA100": 21282, "lin105": 14379,
          "a280": 2579, "pcb442": 50778, "att532": 27686, "pr1002": 259045}
METHOD_RU = {"nn": "NN (жадный)", "ls": "2-opt+Or-opt", "ils": "ILS",
             "ga": "чистый ГА", "ma": "МА"}


def read_csv(name):
    with open(RESULTS / name, newline="") as f:
        return list(csv.DictReader(f))


def have(name):
    return (RESULTS / name).exists()


def plot_e1():
    """Фигура 1: log-log время точных алгоритмов от n."""
    by_algo = defaultdict(lambda: defaultdict(list))
    for row in read_csv("e1.csv"):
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
    fig.savefig(FIGS / "e1_wall.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e2():
    """Фигура 2: время конвергенции 2-opt с/без ускорений (pcb442)."""
    by_mode = defaultdict(list)
    for row in read_csv("e2.csv"):
        by_mode[row["mode"]].append(float(row["time_ms"]))
    modes = ["naive", "neighbors", "full"]
    ru = {"naive": "наивный 2-opt", "neighbors": "+списки соседей", "full": "+don't-look"}
    means = [np.mean(by_mode[m]) for m in modes if by_mode[m]]
    names = [ru[m] for m in modes if by_mode[m]]
    fig, ax = plt.subplots(figsize=(7, 5))
    bars = ax.bar(names, means, color=["#888888", "#5b8db8", "#2e5e8e"])
    for b, v in zip(bars, means):
        ax.text(b.get_x() + b.get_width() / 2, v, f"{v:.0f} мс",
                ha="center", va="bottom")
    ax.set_ylabel("время конвергенции, мс")
    ax.set_title(f"E2: ускорения 2-opt на pcb442")
    ax.grid(True, axis="y", alpha=0.3)
    fig.savefig(FIGS / "e2_accel.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e3():
    """Фигура 3: gap по вариантам LS (старты, Or-opt, мультистарт vs ILS)."""
    by_v = defaultdict(lambda: defaultdict(list))
    for row in read_csv("e3.csv"):
        by_v[row["variant"]][row["instance"]].append(float(row["gap_pct"]))
    variants = ["ls_random", "ls_greedy", "ls_no_oropt", "multistart", "ils"]
    ru = {"ls_random": "LS, случайный старт", "ls_greedy": "LS, жадный старт",
          "ls_no_oropt": "LS без Or-opt", "multistart": "мультистарт LS",
          "ils": "ILS"}
    instances = sorted({r["instance"] for r in read_csv("e3.csv")})
    x = np.arange(len(variants))
    width = 0.8 / len(instances)
    fig, ax = plt.subplots(figsize=(9, 5))
    for k, inst in enumerate(instances):
        vals = [np.mean(by_v[v][inst]) if by_v[v][inst] else 0 for v in variants]
        ax.bar(x + k * width, vals, width, label=inst)
    ax.set_xticks(x + width * (len(instances) - 1) / 2)
    ax.set_xticklabels([ru[v] for v in variants], rotation=12)
    ax.set_ylabel("средний gap, %")
    ax.set_title("E3: качество вариантов локального поиска")
    ax.grid(True, axis="y", alpha=0.3)
    ax.legend()
    fig.savefig(FIGS / "e3_quality.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e4():
    """Фигура 4: тепловая карта сетки pop × P(мутации), стадия 1 (E4)."""
    grid = defaultdict(list)
    for row in read_csv("e4.csv"):
        if row["stage"] != "1":
            continue
        params = json.loads(row["params_json"])
        grid[(params["pop"], params["pm"])].append(float(row["gap_pct"]))
    pops = sorted({k[0] for k in grid})
    pms = sorted({k[1] for k in grid})
    z = np.full((len(pms), len(pops)), np.nan)
    for i, pm in enumerate(pms):
        for j, pop in enumerate(pops):
            vals = grid.get((pop, pm))
            if vals:
                z[i, j] = np.mean(vals)
    fig, ax = plt.subplots(figsize=(7, 5))
    im = ax.imshow(z, cmap="RdYlGn_r", aspect="auto")
    ax.set_xticks(range(len(pops)), [str(p) for p in pops])
    ax.set_yticks(range(len(pms)), [str(p) for p in pms])
    ax.set_xlabel("размер популяции")
    ax.set_ylabel("P(мутации)")
    ax.set_title("E4, стадия 1: средний gap (train), %")
    for i in range(len(pms)):
        for j in range(len(pops)):
            if not np.isnan(z[i, j]):
                ax.text(j, i, f"{z[i, j]:.1f}", ha="center", va="center", fontsize=9)
    fig.colorbar(im, ax=ax, label="средний gap, %")
    fig.savefig(FIGS / "e4_grid.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e5():
    """Фигура 5: итоговые mean±std gap всех методов (усреднение по инстансам)."""
    by_algo = defaultdict(list)
    for row in read_csv("e5.csv"):
        if row["algo"] != "nn":  # NN с gap > 50% сжимает шкалу — показываем отдельно в таблице
            by_algo[row["algo"]].append(float(row["gap_pct"]))
    algos = [a for a in ("ls", "ils", "ga", "ma") if a in by_algo]
    means = [np.mean(by_algo[a]) for a in algos]
    stds = [np.std(by_algo[a]) for a in algos]
    fig, ax = plt.subplots(figsize=(7, 5))
    ax.bar([METHOD_RU[a] for a in algos], means, yerr=stds, capsize=6,
           color=["#2e5e8e", "#4a9b6e", "#c9a227", "#b8443c"][: len(algos)])
    ax.set_ylabel("средний gap ± std, %")
    ax.set_title("E5: качество методов (test-инстансы, 30 seed)")
    ax.grid(True, axis="y", alpha=0.3)
    fig.savefig(FIGS / "e5_mean_gap.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def _gap_series(runs, opt, grid):
    """Ступенчатые кривые best→gap на общей сетке времени; mean по seed."""
    curves = []
    for t, best in runs:
        order = np.argsort(t)
        t, best = np.asarray(t)[order], np.asarray(best)[order]
        idx = np.searchsorted(t, grid, side="right") - 1
        gap = np.where(idx >= 0, (best[np.clip(idx, 0, None)] - opt) / opt * 100, np.nan)
        curves.append(gap)
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", category=RuntimeWarning)
        return np.nanmean(np.vstack(curves), axis=0)


def plot_e6():
    """Фигура 6 (главная): сходимость «gap от времени» всех эвристик."""
    runs = defaultdict(lambda: ([], []))
    for row in read_csv("e6_progress.csv"):
        key = (row["algo"], row["instance"], int(row["seed"]))
        runs[key][0].append(float(row["t_ms"]) + 1.0)  # t>0 для лог-оси
        runs[key][1].append(float(row["best"]))
    instances = sorted({k[1] for k in runs})
    algos = sorted({k[0] for k in runs})
    colors = {"ls": "#2e5e8e", "ils": "#4a9b6e", "ga": "#c9a227", "ma": "#b8443c"}
    fig, axes = plt.subplots(1, len(instances), figsize=(6 * len(instances), 5),
                             sharey=False)
    if len(instances) == 1:
        axes = [axes]
    for ax, inst in zip(axes, instances):
        budget = max(t for (a, i, s), (t, _) in runs.items() if i == inst for t in t)
        grid = np.geomspace(1.0, budget, 60)
        for algo in algos:
            seeds = [v for k, v in runs.items() if k[0] == algo and k[1] == inst]
            mean_gap = _gap_series(seeds, OPTIMA[inst], grid)
            ax.semilogx(grid / 1000.0, mean_gap, label=METHOD_RU.get(algo, algo),
                        color=colors.get(algo))
        ax.set_xlabel("время, с")
        ax.set_title(inst)
        ax.grid(True, which="both", alpha=0.3)
        ax.legend()
    axes[0].set_ylabel("gap от оптимума, %")
    fig.suptitle("E6: сходимость «gap от времени» (усреднение по 30 seed)", y=1.02)
    fig.savefig(FIGS / "e6_convergence.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e8():
    """Фигура 7: разнообразие популяций ГА vs МА по поколениям."""
    by_key = defaultdict(lambda: defaultdict(list))
    for row in read_csv("e8.csv"):
        key = (row["algo"], row["instance"])
        by_key[key][int(row["gen"])].append(float(row["diversity"]))
    instances = sorted({k[1] for k in by_key})
    fig, axes = plt.subplots(1, len(instances), figsize=(6 * len(instances), 5))
    if len(instances) == 1:
        axes = [axes]
    colors = {"ga": "#c9a227", "ma": "#b8443c"}
    for ax, inst in zip(axes, instances):
        for algo in ("ga", "ma"):
            gens = sorted(by_key[(algo, inst)])
            if not gens:
                continue
            means = [np.mean(by_key[(algo, inst)][g]) for g in gens]
            ax.plot(gens, means, label={"ga": "чистый ГА", "ma": "МА"}[algo],
                    color=colors[algo])
        ax.set_xlabel("поколение")
        ax.set_title(inst)
        ax.grid(True, alpha=0.3)
        ax.legend()
    axes[0].set_ylabel("разнообразие (норм. Хэмминг)")
    fig.suptitle("E8: «дыхание» популяций", y=1.02)
    fig.savefig(FIGS / "e8_diversity.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_tours():
    """Фигура 8: лучшие туры на eil51 (MA из E5) — для красоты в тексте."""
    tours = json.loads((RESULTS / "e5_tours.json").read_text())
    coords = {}
    in_sec = False
    for line in open(DATA / "eil51.tsp"):
        line = line.strip()
        if line == "NODE_COORD_SECTION":
            in_sec = True
            continue
        if line == "EOF" or not line:
            continue
        if in_sec:
            p = line.split()
            coords[int(p[0]) - 1] = (float(p[1]), float(p[2]))
    fig, ax = plt.subplots(figsize=(6, 6))
    for name in ("ma_eil51", "nn_eil51"):
        if name not in tours:
            continue
        tour = tours[name]
        xs = [coords[c][0] for c in tour] + [coords[tour[0]][0]]
        ys = [coords[c][1] for c in tour] + [coords[tour[0]][1]]
        ax.plot(xs, ys, marker="o", ms=4, lw=1,
                label={"ma_eil51": "тур МА", "nn_eil51": "тур NN"}[name])
    ax.set_title("Лучшие туры на eil51 (оптимум 426)")
    ax.set_xlabel("x")
    ax.set_ylabel("y")
    ax.grid(True, alpha=0.3)
    ax.legend()
    ax.set_aspect("equal")
    fig.savefig(FIGS / "tours_eil51.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def main():
    FIGS.mkdir(parents=True, exist_ok=True)
    jobs = [
        ("e1", "e1.csv", plot_e1),
        ("e2", "e2.csv", plot_e2),
        ("e3", "e3.csv", plot_e3),
        ("e4", "e4.csv", plot_e4),
        ("e5", "e5.csv", plot_e5),
        ("e6", "e6_progress.csv", plot_e6),
        ("e8", "e8.csv", plot_e8),
        ("tours", "e5_tours.json", plot_tours),
    ]
    for name, source, fn in jobs:
        if have(source):
            fn()
            print(f"{name}: → {FIGS}", file=sys.stderr)
        else:
            print(f"{name}: нет {RESULTS / source} — пропуск", file=sys.stderr)


if __name__ == "__main__":
    main()
