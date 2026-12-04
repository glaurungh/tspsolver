#!/usr/bin/env python3
"""Оркестратор экспериментов: запускает ./tsp-solver как процесс, построчно
читает JSONL со stdout и пишет CSV в results/.

Timing-прогоны — строго последовательно (plan.md §8.2): параллельность здесь
не используется вовсе. Схема единого CSV — plan.md §8.4 (params_json обязателен).

Подкоманды (каркас M1; остальные сетки добавляются вехами M2–M6):
  gen-e1 [--max-n N]   — сгенерировать случайные инстансы E1 в results/instances/
  e1 [--max-n N]       — «стена» точных алгоритмов: время и память по n → results/e1.csv
  e4 [--jobs N]        — сетка гиперпараметров ГА на train-инстансах (plan §6.4) → results/e4.csv

Параллельность (--jobs) допустима только для сбора статистики gap (E4);
timing-прогоны (E1) выполняются строго последовательно (AGENTS.md §4 п.10).
"""

import argparse
import csv
import json
import os
import random
import re
import shutil
import subprocess
import sys
import time
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOLVER = ROOT / "tsp-solver"
RESULTS = ROOT / "results"
INSTANCES = RESULTS / "instances"
DATA = ROOT / "data"

E1_NS = list(range(10, 23, 2))  # 10, 12, ..., 22
E1_PER_N = 5
E1_FIELDS = ["algo", "n", "instance", "seed", "best", "time_ms", "wall_ms",
             "peak_mem_kb", "git_hash"]

# E4: подбор гиперпараметров ГА — только train-инстансы (AGENTS.md §4 п.9).
TRAIN_INSTANCES = ["kroA100", "lin105"]
E4_SEEDS = 10
E4_BUDGET_S = 10
E4_DEFAULTS = {"pop": 100, "pm": 0.1, "pc": 0.9, "k": 3, "elitism": 0.02,
               "replacement": "generational"}
E4_FIELDS = ["stage", "params_json", "instance", "seed", "best", "gap_pct",
             "time_ms", "git_hash"]


def solve(algo, instance, seed, take_first=None, time_limit=None, progress=False,
          params=None, mem_measure=False):
    """Один запуск солвера. Возвращает dict: meta, progress[], result, wall_ms,
    peak_mem_kb (если mem_measure и есть /usr/bin/time).

    Любая не-JSON строка stdout — исключение: stdout обязан быть чистым JSONL.
    """
    cmd = [str(SOLVER), "-algo", algo, "-instance", str(instance), "-seed", str(seed)]
    if take_first:
        cmd += ["-take-first", str(take_first)]
    if time_limit:
        cmd += ["-time-limit", time_limit]
    if progress:
        cmd += ["-progress"]
    if params:
        cmd += ["-params", json.dumps(params)]
    if mem_measure and shutil.which("/usr/bin/time"):
        cmd = ["/usr/bin/time", "-v"] + cmd

    t0 = time.perf_counter()
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    meta, result, progress_lines = None, None, []
    for raw in proc.stdout:
        line = raw.strip()
        if not line:
            continue
        obj = json.loads(line)
        kind = obj.get("type")
        if kind == "meta":
            meta = obj
        elif kind == "progress":
            progress_lines.append(obj)
        elif kind == "result":
            result = obj
        else:
            raise RuntimeError(f"неизвестный тип строки протокола: {line[:120]}")
    stderr = proc.stderr.read()
    rc = proc.wait()
    wall_ms = round((time.perf_counter() - t0) * 1000)
    if rc != 0:
        raise RuntimeError(f"солвер завершился с кодом {rc}: {stderr.strip()[:400]}")
    if meta is None or result is None:
        raise RuntimeError("протокол неполный: нет meta или result")

    peak_mem_kb = None
    if mem_measure:
        m = re.search(r"Maximum resident set size \(kbytes\): (\d+)", stderr)
        if m:
            peak_mem_kb = int(m.group(1))
    return {"meta": meta, "progress": progress_lines, "result": result,
            "wall_ms": wall_ms, "peak_mem_kb": peak_mem_kb}


def gen_e1(max_n):
    """Случайные евклидовы инстансы: координаты из равномерного квадрата
    1000×1000 (plan.md §4.6). Детерминированы по (n, k)."""
    INSTANCES.mkdir(parents=True, exist_ok=True)
    for n in E1_NS:
        if n > max_n:
            break
        for k in range(E1_PER_N):
            path = INSTANCES / f"e1_n{n:02d}_s{k}.tsp"
            if path.exists():
                continue
            rnd = random.Random(n * 100 + k)
            lines = [f"NAME : e1_n{n:02d}_s{k}", "TYPE : TSP", f"DIMENSION : {n}",
                     "EDGE_WEIGHT_TYPE : EUC_2D", "NODE_COORD_SECTION"]
            for city in range(1, n + 1):
                lines.append(f"{city} {rnd.randint(0, 1000)} {rnd.randint(0, 1000)}")
            lines.append("EOF")
            path.write_text("\n".join(lines) + "\n")
            print(f"сгенерирован {path.name}", file=sys.stderr)


def cmd_e1(max_n):
    if not SOLVER.exists():
        sys.exit("нет бинарника tsp-solver — соберите: go build -o tsp-solver ./cmd/solver")
    gen_e1(max_n)
    RESULTS.mkdir(exist_ok=True)
    rows = []
    for n in [x for x in E1_NS if x <= max_n]:
        algos = ["bruteforce"] if n <= 12 else ["exact"]
        for algo in algos:
            # Прогрев: один холостой запуск на первом инстансе (plan.md §8.2 п.5).
            solve(algo, INSTANCES / f"e1_n{n:02d}_s0.tsp", 0)
            for k in range(E1_PER_N):
                inst = INSTANCES / f"e1_n{n:02d}_s{k}.tsp"
                out = solve(algo, inst, k, mem_measure=True)
                res = out["result"]
                rows.append({
                    "algo": algo, "n": n, "instance": inst.name, "seed": k,
                    "best": res["best"], "time_ms": res["elapsed_ms"],
                    "wall_ms": out["wall_ms"], "peak_mem_kb": out["peak_mem_kb"],
                    "git_hash": res["git_hash"][:12],
                })
                mem = out["peak_mem_kb"]
                mem_s = f", память {mem} КиБ" if mem else ""
                print(f"{algo} n={n} s={k}: {res['best']} за {res['elapsed_ms']} мс{mem_s}",
                      file=sys.stderr)
    with open(RESULTS / "e1.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=E1_FIELDS)
        w.writeheader()
        w.writerows(rows)
    print(f"→ {RESULTS / 'e1.csv'}", file=sys.stderr)


def e4_run_one(task):
    """Один запуск ГА для сетки E4: (stage, cfg, instance, seed) → строка CSV."""
    stage, cfg, inst, seed = task
    out = solve("ga", DATA / f"{inst}.tsp", seed, time_limit=f"{E4_BUDGET_S}s", params=cfg)
    res = out["result"]
    return {
        "stage": stage,
        "params_json": json.dumps(cfg, sort_keys=True),
        "instance": inst,
        "seed": seed,
        "best": res["best"],
        "gap_pct": res["gap_pct"],
        "time_ms": res["elapsed_ms"],
        "git_hash": res["git_hash"][:12],
    }


def cmd_e4(max_jobs):
    """Стадийный поиск гиперпараметров ГА — координатный спуск по трём
    стадиям плана §6.4; метрика — средний gap по train-инстансам и seed'ам.
    Параллельность — только сбор gap-статистики (plan §8.2 п.3)."""
    if not SOLVER.exists():
        sys.exit("нет бинарника tsp-solver — соберите: go build -o tsp-solver ./cmd/solver")
    RESULTS.mkdir(exist_ok=True)
    base = dict(E4_DEFAULTS)
    stages = [
        (1, [{"pop": p, "pm": m} for p in (50, 100, 200, 400)
             for m in (0.05, 0.1, 0.2)]),
        (2, [{"pc": p, "k": k} for p in (0.7, 0.9, 1.0) for k in (2, 3, 5)]),
        (3, [{"elitism": e, "replacement": r} for e in (0.01, 0.02, 0.05)
             for r in ("generational", "steady-state")]),
    ]
    all_rows = []
    for stage_no, variants in stages:
        tasks = []
        for v in variants:
            cfg = dict(base)
            cfg.update(v)
            for inst in TRAIN_INSTANCES:
                for seed in range(E4_SEEDS):
                    tasks.append((stage_no, cfg, inst, seed))
        print(f"E4 стадия {stage_no}: {len(variants)} конфигураций, "
              f"{len(tasks)} прогонов", file=sys.stderr)
        t0 = time.perf_counter()
        with ThreadPoolExecutor(max_workers=max_jobs) as ex:
            futures = [ex.submit(e4_run_one, t) for t in tasks]
            done = 0
            for f in as_completed(futures):
                all_rows.append(f.result())
                done += 1
                if done % 20 == 0:
                    rate = done / (time.perf_counter() - t0)
                    print(f"  {done}/{len(tasks)} ({rate:.1f} прогонов/с)",
                          file=sys.stderr)
        agg = defaultdict(list)
        for row in all_rows:
            if row["stage"] == stage_no:
                agg[row["params_json"]].append(row["gap_pct"])
        ranked = sorted(agg.items(), key=lambda kv: sum(kv[1]) / len(kv[1]))
        best_params, gaps = ranked[0]
        best_mean = sum(gaps) / len(gaps)
        base.update(json.loads(best_params))
        print(f"E4 стадия {stage_no}: лучший конфиг {best_params} "
              f"(средний gap {best_mean:.2f}%) → base: {base}", file=sys.stderr)

    with open(RESULTS / "e4.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=E4_FIELDS)
        w.writeheader()
        w.writerows(all_rows)
    best_path = RESULTS / "e4_best.json"
    best_path.write_text(json.dumps({"config": base}, ensure_ascii=False, indent=2) + "\n")
    print(f"→ {RESULTS / 'e4.csv'}", file=sys.stderr)
    print(f"→ {best_path}: {base}", file=sys.stderr)


def main():
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    p1 = sub.add_parser("gen-e1", help="сгенерировать инстансы E1")
    p1.add_argument("--max-n", type=int, default=22, help="максимальное n (24 — если хватит RAM)")
    p2 = sub.add_parser("e1", help="стена точных алгоритмов (E1)")
    p2.add_argument("--max-n", type=int, default=22, help="максимальное n (24 — если хватит RAM)")
    p4 = sub.add_parser("e4", help="сетка гиперпараметров ГА на train (E4)")
    p4.add_argument("--jobs", type=int, default=min(16, (os.cpu_count() or 2)),
                    help="параллельных прогонов (только gap-статистика)")
    args = ap.parse_args()
    if args.cmd == "gen-e1":
        gen_e1(args.max_n)
    elif args.cmd == "e1":
        cmd_e1(args.max_n)
    elif args.cmd == "e4":
        cmd_e4(args.jobs)


if __name__ == "__main__":
    main()
