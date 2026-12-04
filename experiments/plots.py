#!/usr/bin/env python3
"""plots.py — все фигуры из results/*.csv в results/figs/ (plan.md §9.2).

Подписи на русском (DejaVu Sans рисует кириллицу из коробки), 300 dpi.
Разделение по типам алгоритмов: точные — рост сложности (E1),
эвристические — сходимость (E2, E6). Числа на осях < 1000 — в обычной
(не степенной) записи. Недостающие CSV пропускаются с записью в stderr.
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
from matplotlib.ticker import FuncFormatter, NullFormatter

ROOT = Path(__file__).resolve().parent.parent
RESULTS = ROOT / "results"
FIGS = RESULTS / "figs"
DATA = ROOT / "data"

OPTIMA = {"eil51": 426, "berlin52": 7542, "kroA100": 21282, "lin105": 14379,
          "a280": 2579, "pcb442": 50778, "att532": 27686, "pr1002": 259045}
METHOD_RU = {"nn": "NN (жадный)", "ls": "2-opt+Or-opt", "ils": "ILS",
             "ga": "чистый ГА", "ma": "МА"}
E5_INSTANCES = ["eil51", "berlin52", "a280", "pcb442", "att532"]
E5_METHODS = ["nn", "ls", "ils", "ga", "ma"]


def read_csv(name):
    with open(RESULTS / name, newline="") as f:
        return list(csv.DictReader(f))


def have(name):
    return (RESULTS / name).exists()


def plain_log(x, _pos=None):
    """Числа < 1000 — обычной записью (0.001, 20, 500), дальше — степенная."""
    if 0 < x < 1000:
        return f"{x:g}"
    if x >= 1000:
        return f"{x:g}" if x < 10000 else f"$10^{{{int(round(np.log10(x)))}}}$"
    return ""


def set_plain_log(axis):
    axis.set_major_formatter(FuncFormatter(plain_log))
    axis.set_minor_formatter(NullFormatter())


def plot_e1():
    """Фигура 1: рост сложности точных алгоритмов — время от n (log-log)."""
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
    ax.set_ylabel("время вычислений, мс")
    ax.set_title("E1: рост сложности точных алгоритмов («стена» перебора)")
    ax.grid(True, which="both", alpha=0.3)
    ax.legend()
    ns_all = sorted({n for d in by_algo.values() for n in d})
    ax.set_xticks(ns_all)
    set_plain_log(ax.xaxis)
    set_plain_log(ax.yaxis)
    fig.savefig(FIGS / "e1_wall.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e2():
    """Фигура 2: время сходимости 2-opt с/без ускорений (pcb442)."""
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
    ax.set_ylabel("время сходимости, мс")
    ax.set_title("E2: сходимость 2-opt с ускорениями (pcb442)")
    ax.grid(True, axis="y", alpha=0.3)
    fig.savefig(FIGS / "e2_accel.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e3():
    """Фигура 3: отклонение по вариантам LS (старты, Or-opt, мультистарт vs ILS)."""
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
    ax.set_ylabel("отклонение от оптимума, %")
    ax.set_title("E3: сходимость вариантов локального поиска (30 запусков)")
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
    ax.set_title("E4, стадия 1: среднее отклонение (train), %")
    for i in range(len(pms)):
        for j in range(len(pops)):
            if not np.isnan(z[i, j]):
                ax.text(j, i, f"{z[i, j]:.1f}", ha="center", va="center", fontsize=9)
    fig.colorbar(im, ax=ax, label="среднее отклонение, %")
    fig.savefig(FIGS / "e4_grid.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e5():
    """Фигура 5: сравнение качества всех методов по всем инстансам
    (среднее ± std отклонение по 30 запускам; все методы, включая NN)."""
    by_key = defaultdict(list)
    for row in read_csv("e5.csv"):
        by_key[(row["algo"], row["instance"])].append(float(row["gap_pct"]))
    insts = [i for i in E5_INSTANCES if any((m, i) in by_key for m in E5_METHODS)]
    methods = [m for m in E5_METHODS if any((m, i) in by_key for i in insts)]
    x = np.arange(len(insts))
    width = 0.8 / len(methods)
    colors = ["#7f7f7f", "#2e5e8e", "#4a9b6e", "#c9a227", "#b8443c"]
    fig, ax = plt.subplots(figsize=(11, 5.5))
    for k, m in enumerate(methods):
        means, stds = [], []
        for inst in insts:
            vals = by_key[(m, inst)]
            mean = np.mean(vals)
            means.append(mean)
            stds.append(np.std(vals))
        bars = ax.bar(x + k * width, means, width, yerr=stds, capsize=2,
                      label=METHOD_RU[m], color=colors[k % len(colors)])
        for b, v in zip(bars, means):
            if v >= 3:
                ax.text(b.get_x() + b.get_width() / 2, v, f"{v:.1f}",
                        ha="center", va="bottom", fontsize=8)
    ax.set_xticks(x + width * (len(methods) - 1) / 2)
    ax.set_xticklabels(insts)
    ax.set_ylabel("отклонение от оптимума, %")
    ax.set_title("E5: сравнение качества всех методов по всем инстансам "
                 "(среднее ± std, 30 запусков)")
    ax.grid(True, axis="y", alpha=0.3)
    ax.legend()
    fig.savefig(FIGS / "e5_mean_gap.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def _gap_series(runs, opt, grid):
    """Ступенчатые кривые best→отклонение на общей сетке времени; mean по запускам."""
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
    """Фигура 6 (главная): сходимость эвристических алгоритмов — отклонение
    от оптимума в зависимости от времени работы."""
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
        ax.set_xlabel("время работы, с")
        ax.set_title(f"{inst} (оптимум {OPTIMA[inst]})")
        ax.grid(True, which="both", alpha=0.3)
        ax.legend()
        set_plain_log(ax.xaxis)
    axes[0].set_ylabel("отклонение от оптимума, %")
    fig.suptitle("E6: сходимость эвристических алгоритмов (усреднение по 30 запускам)",
                 y=1.02)
    fig.savefig(FIGS / "e6_convergence.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_e8():
    """Фигура 7: динамика разнообразия популяций ГА и МА по поколениям.
    Отдельные запуски — тонкими полупрозрачными линиями, среднее — жирной."""
    raw = defaultdict(lambda: defaultdict(dict))  # (algo, inst) -> seed -> {gen: div}
    for row in read_csv("e8.csv"):
        raw[(row["algo"], row["instance"])][int(row["seed"])][int(row["gen"])] = \
            float(row["diversity"])
    instances = sorted({k[1] for k in raw})
    fig, axes = plt.subplots(1, len(instances), figsize=(6 * len(instances), 5))
    if len(instances) == 1:
        axes = [axes]
    colors = {"ga": "#c9a227", "ma": "#b8443c"}
    labels = {"ga": "чистый ГА", "ma": "МА"}
    for ax, inst in zip(axes, instances):
        for algo in ("ga", "ma"):
            per_seed = raw.get((algo, inst), {})
            if not per_seed:
                continue
            for seed, series in sorted(per_seed.items()):
                gens = sorted(series)
                ax.plot(gens, [series[g] for g in gens], color=colors[algo],
                        alpha=0.2, lw=0.8)
            gens = sorted({g for series in per_seed.values() for g in series})
            means = [np.mean([series[g] for series in per_seed.values() if g in series])
                     for g in gens]
            ax.plot(gens, means, color=colors[algo], lw=2,
                    label=labels[algo] + " (среднее)")
        ax.set_xlabel("поколение")
        ax.set_title(f"{inst}: разнообразие популяции по поколениям")
        ax.grid(True, alpha=0.3)
        ax.legend()
    axes[0].set_ylabel("разнообразие (нормированное расстояние Хэмминга)")
    fig.suptitle("E8: динамика разнообразия популяций "
                 "(1 — особи максимально различны, 0 — популяция выродилась; "
                 "тонкие линии — отдельные запуски)",
                 y=1.02)
    fig.savefig(FIGS / "e8_diversity.png", dpi=300, bbox_inches="tight")
    plt.close(fig)


def _tour_figure(name, tour, coords, title):
    fig, ax = plt.subplots(figsize=(6, 6))
    xs = [coords[c][0] for c in tour] + [coords[tour[0]][0]]
    ys = [coords[c][1] for c in tour] + [coords[tour[0]][1]]
    ax.plot(xs, ys, marker="o", ms=4, lw=1, color="#2e5e8e")
    ax.set_title(title)
    ax.set_xlabel("x")
    ax.set_ylabel("y")
    ax.grid(True, alpha=0.3)
    ax.set_aspect("equal")
    fig.savefig(FIGS / name, dpi=300, bbox_inches="tight")
    plt.close(fig)


def plot_tours():
    """Фигуры 8: лучшие маршруты — каждый метод на отдельном графике."""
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
    titles = {"ma_eil51": "Лучший маршрут МА на eil51 (достигнут оптимум 426)",
              "nn_eil51": "Лучший маршрут жадного алгоритма NN на eil51 "
                          "(отклонение 8.7%)"}
    for name in ("ma_eil51", "nn_eil51"):
        if name not in tours:
            print(f"tours: нет {name} в e5_tours.json — пропуск", file=sys.stderr)
            continue
        _tour_figure(f"tour_{name.split('_')[0]}_eil51.png", tours[name], coords,
                     titles[name])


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
