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


def instance_dimension(path):
    """DIMENSION из заголовка .tsp (для выбора бюджета времени)."""
    with open(path) as f:
        for line in f:
            if line.upper().startswith("DIMENSION"):
                return int(line.split(":")[1])
    raise ValueError(f"нет DIMENSION в {path}")


def budget_for(instance):
    """Равный бюджет времени (план §8.2 п.2): 10 c для n ≤ 105, 60 c для n ≥ 280."""
    n = instance_dimension(DATA / f"{instance}.tsp")
    return "10s" if n <= 105 else "60s"


def go_version():
    try:
        out = subprocess.run(["go", "version"], capture_output=True, text=True, timeout=10)
        return out.stdout.strip().split()[2]
    except Exception:
        return ""


def cpu_model():
    try:
        for line in open("/proc/cpuinfo"):
            if "model name" in line:
                return line.split(":", 1)[1].strip()
    except Exception:
        pass
    return "unknown"


def run_parallel(tasks, fn, jobs, label=""):
    """Пул потоков над subprocess-задачами: сбор gap-статистики (plan §8.2 п.3).
    ВАЖНО: для timing-экспериментов не использовать — только последовательно."""
    rows = []
    t0 = time.perf_counter()
    with ThreadPoolExecutor(max_workers=jobs) as ex:
        futures = [ex.submit(fn, t) for t in tasks]
        for i, f in enumerate(as_completed(futures), 1):
            rows.append(f.result())
            if i % 50 == 0:
                print(f"  {label}{i}/{len(tasks)} ({i / (time.perf_counter() - t0):.1f} прогонов/с)",
                      file=sys.stderr)
    return rows


# ---------- E2: ускорения LS на pcb442 (строго последовательно, timing!) ----------

E2_INSTANCE = "pcb442"
E2_MODES = [("naive", {"accel": "naive"}), ("neighbors", {"accel": "neighbors"}),
            ("full", {"accel": "full"})]
E2_SEEDS = 10
E2_FIELDS = ["mode", "instance", "seed", "best", "gap_pct", "time_ms", "git_hash"]


def cmd_e2():
    if not SOLVER.exists():
        sys.exit("нет бинарника tsp-solver — соберите: go build -o tsp-solver ./cmd/solver")
    RESULTS.mkdir(exist_ok=True)
    rows = []
    for mode, params in E2_MODES:
        # Прогрев перед замерами (plan §8.2 п.5), затем последовательные прогоны.
        solve("ls", DATA / f"{E2_INSTANCE}.tsp", 0, time_limit="60s", params=params)
        for seed in range(E2_SEEDS):
            out = solve("ls", DATA / f"{E2_INSTANCE}.tsp", seed, time_limit="60s", params=params)
            res = out["result"]
            rows.append({"mode": mode, "instance": E2_INSTANCE, "seed": seed,
                         "best": res["best"], "gap_pct": res["gap_pct"],
                         "time_ms": res["elapsed_ms"], "git_hash": res["git_hash"][:12]})
            print(f"e2 {mode} s={seed}: {res['elapsed_ms']} мс", file=sys.stderr)
    with open(RESULTS / "e2.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=E2_FIELDS)
        w.writeheader()
        w.writerows(rows)
    print(f"→ {RESULTS / 'e2.csv'}", file=sys.stderr)


# ---------- E3: качество LS: старты, Or-opt, мультистарт vs ILS ----------

E3_INSTANCES = ["eil51", "kroA100"]
E3_SEEDS = 30
E3_BUDGET = "10s"
E3_VARIANTS = [
    ("ls_random", "ls", {"accel": "full"}),
    ("ls_greedy", "ls", {"accel": "full", "start": "greedy"}),
    ("ls_no_oropt", "ls", {"accel": "full", "oropt": False}),
    ("ils", "ils", {}),
]
E3_FIELDS = ["variant", "instance", "seed", "best", "gap_pct", "time_ms", "git_hash"]


def e3_one(task):
    variant, algo, params, inst, seed = task
    out = solve(algo, DATA / f"{inst}.tsp", seed, time_limit=E3_BUDGET, params=params)
    res = out["result"]
    return {"variant": variant, "instance": inst, "seed": seed, "best": res["best"],
            "gap_pct": res["gap_pct"], "time_ms": res["elapsed_ms"],
            "git_hash": res["git_hash"][:12]}


def e3_multistart_one(task):
    """Мультистарт: 5 независимых LS по 2 c (суммарно 10 c), лучший результат."""
    inst, seed = task
    best, best_gap, total = None, None, 0
    for i in range(5):
        out = solve("ls", DATA / f"{inst}.tsp", seed * 10 + i, time_limit="2s",
                    params={"accel": "full"})
        res = out["result"]
        total += res["elapsed_ms"]
        if best is None or res["best"] < best:
            best, best_gap = res["best"], res["gap_pct"]
    return {"variant": "multistart", "instance": inst, "seed": seed, "best": best,
            "gap_pct": best_gap, "time_ms": total, "git_hash": res["git_hash"][:12]}


def cmd_e3(jobs):
    tasks = [(v, a, p, inst, s) for v, a, p in E3_VARIANTS
             for inst in E3_INSTANCES for s in range(E3_SEEDS)]
    rows = run_parallel(tasks, e3_one, jobs, "e3 ")
    ms_tasks = [(inst, s) for inst in E3_INSTANCES for s in range(E3_SEEDS)]
    rows += run_parallel(ms_tasks, e3_multistart_one, jobs, "e3 ms ")
    with open(RESULTS / "e3.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=E3_FIELDS)
        w.writeheader()
        w.writerows(rows)
    print(f"→ {RESULTS / 'e3.csv'}", file=sys.stderr)


# ---------- E5: главная таблица: NN/ls/ILS/ГА/МА на test, 30 seed ----------

E5_TEST = ["eil51", "berlin52", "a280", "pcb442", "att532"]
E5_SEEDS = 30
E5_METHODS = [
    ("nn", "ls", {"accel": "none", "start": "greedy"}),
    ("ls", "ls", {"accel": "full"}),
    ("ils", "ils", {}),
    ("ga", "ga", {}),
    ("ma", "ma", {}),
]
E5_FIELDS = ["algo", "instance", "seed", "best", "gap_pct", "time_to_best_ms",
             "total_ms", "evals", "git_hash", "go_version", "cpu", "params_json"]


def e5_one(task):
    method, algo, params, inst, seed = task
    out = solve(algo, DATA / f"{inst}.tsp", seed, time_limit=budget_for(inst), params=params)
    res = out["result"]
    row = {"algo": method, "instance": inst, "seed": seed, "best": res["best"],
           "gap_pct": res["gap_pct"], "time_to_best_ms": res["time_to_best_ms"],
           "total_ms": res["elapsed_ms"], "evals": res["evals"],
           "git_hash": res["git_hash"][:12], "go_version": go_version(),
           "cpu": cpu_model(), "params_json": json.dumps(params, sort_keys=True)}
    return row, res["tour"]


def cmd_e5(jobs):
    tasks = [(m, a, p, inst, s) for m, a, p in E5_METHODS
             for inst in E5_TEST for s in range(E5_SEEDS)]
    print(f"E5: {len(tasks)} прогонов", file=sys.stderr)
    rows, tours = [], {}
    best_gap = {}
    t0 = time.perf_counter()
    with ThreadPoolExecutor(max_workers=jobs) as ex:
        futures = [ex.submit(e5_one, t) for t in tasks]
        for i, f in enumerate(as_completed(futures), 1):
            row, tour = f.result()
            rows.append(row)
            key = (row["algo"], row["instance"])
            if key not in best_gap or row["gap_pct"] < best_gap[key]:
                best_gap[key] = row["gap_pct"]
                tours[f"{row['algo']}_{row['instance']}"] = tour
            if i % 50 == 0:
                print(f"  e5 {i}/{len(tasks)} ({i / (time.perf_counter() - t0):.2f} прогонов/с)",
                      file=sys.stderr)
    with open(RESULTS / "e5.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=E5_FIELDS)
        w.writeheader()
        w.writerows(rows)
    (RESULTS / "e5_tours.json").write_text(json.dumps(tours))
    print(f"→ {RESULTS / 'e5.csv'}", file=sys.stderr)


# ---------- E6: кривые сходимости gap(t) ----------

E6_INSTANCES = ["eil51", "kroA100", "pcb442"]
E6_SEEDS = 30
E6_METHODS = [("ls", "ls", {"accel": "full"}), ("ils", "ils", {}),
              ("ga", "ga", {}), ("ma", "ma", {})]
E6_FIELDS = ["algo", "instance", "seed", "t_ms", "iter", "best"]


def e6_one(task):
    method, algo, params, inst, seed = task
    out = solve(algo, DATA / f"{inst}.tsp", seed, time_limit=budget_for(inst),
                params=params, progress=True)
    res = out["result"]
    rows = [{"algo": method, "instance": inst, "seed": seed, "t_ms": p["elapsed_ms"],
             "iter": p["iter"], "best": p["best"]} for p in out["progress"]]
    # Финальная точка: быстрые алгоритмы (LS сходится за десятки мс) успевают
    # закончиться до первого throttled-прогресса — без этой точки кривая
    # выглядела бы плоской на начальной длине.
    rows.append({"algo": method, "instance": inst, "seed": seed,
                 "t_ms": max(res["elapsed_ms"], 1), "iter": res["iters"],
                 "best": res["best"]})
    final = {"algo": method, "instance": inst, "seed": seed, "best": res["best"],
             "gap_pct": res["gap_pct"]}
    return rows, final


def cmd_e6(jobs):
    tasks = [(m, a, p, inst, s) for m, a, p in E6_METHODS
             for inst in E6_INSTANCES for s in range(E6_SEEDS)]
    print(f"E6: {len(tasks)} прогонов с -progress", file=sys.stderr)
    prog_rows, final_rows = [], []
    with ThreadPoolExecutor(max_workers=jobs) as ex:
        futures = [ex.submit(e6_one, t) for t in tasks]
        for i, f in enumerate(as_completed(futures), 1):
            rows, final = f.result()
            prog_rows += rows
            final_rows.append(final)
            if i % 25 == 0:
                print(f"  e6 {i}/{len(tasks)}", file=sys.stderr)
    with open(RESULTS / "e6_progress.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=E6_FIELDS)
        w.writeheader()
        w.writerows(prog_rows)
    with open(RESULTS / "e6_result.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=["algo", "instance", "seed", "best", "gap_pct"])
        w.writeheader()
        w.writerows(final_rows)
    print(f"→ {RESULTS / 'e6_progress.csv'} ({len(prog_rows)} строк)", file=sys.stderr)


# ---------- E7: абляция МА (жёсткие инстансы: на лёгких все варианты дают 0) ----------

E7_INSTANCES = ["pcb442", "att532"]
E7_SEEDS = 10
E7_VARIANTS = [
    ("ma_full", {}),
    ("ma_no_mutation", {"pm": 1e-9}),
    ("ma_no_restart", {"stagnation": 1000000}),
    ("ma_no_oropt", {"oropt": False}),
]
E7_FIELDS = ["variant", "instance", "seed", "best", "gap_pct", "time_ms",
             "git_hash", "params_json"]


def e7_one(task):
    variant, params, inst, seed = task
    out = solve("ma", DATA / f"{inst}.tsp", seed, time_limit=budget_for(inst), params=params)
    res = out["result"]
    return {"variant": variant, "instance": inst, "seed": seed, "best": res["best"],
            "gap_pct": res["gap_pct"], "time_ms": res["elapsed_ms"],
            "git_hash": res["git_hash"][:12], "params_json": json.dumps(params, sort_keys=True)}


def cmd_e7(jobs):
    tasks = [(v, p, inst, s) for v, p in E7_VARIANTS
             for inst in E7_INSTANCES for s in range(E7_SEEDS)]
    rows = run_parallel(tasks, e7_one, jobs, "e7 ")
    with open(RESULTS / "e7.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=E7_FIELDS)
        w.writeheader()
        w.writerows(rows)
    print(f"→ {RESULTS / 'e7.csv'}", file=sys.stderr)


# ---------- E8: разнообразие популяций ГА vs МА ----------

E8_INSTANCES = ["eil51", "kroA100"]
E8_SEEDS = 5
E8_BUDGET = "10s"
E8_FIELDS = ["algo", "instance", "seed", "gen", "diversity"]


def e8_one(task):
    algo, inst, seed = task
    out = solve(algo, DATA / f"{inst}.tsp", seed, time_limit=E8_BUDGET,
                params={}, progress=True)
    return [{"algo": algo, "instance": inst, "seed": seed, "gen": p["iter"],
             "diversity": p["diversity"]} for p in out["progress"] if "diversity" in p]


def cmd_e8(jobs):
    tasks = [(a, inst, s) for a in ("ga", "ma") for inst in E8_INSTANCES
             for s in range(E8_SEEDS)]
    rows = run_parallel(tasks, e8_one, jobs, "e8 ")
    flat = [r for chunk in rows for r in chunk]
    with open(RESULTS / "e8.csv", "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=E8_FIELDS)
        w.writeheader()
        w.writerows(flat)
    print(f"→ {RESULTS / 'e8.csv'} ({len(flat)} строк)", file=sys.stderr)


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
    for name, help_ in (("e2", "ускорения LS на pcb442, строго последовательно (E2)"),
                        ("e3", "качество LS: старты/Or-opt/мультистарт vs ILS (E3)"),
                        ("e5", "главная таблица: NN/ls/ILS/ГА/МА, 30 seed (E5)"),
                        ("e6", "кривые сходимости gap(t) с -progress (E6)"),
                        ("e7", "абляция МА (E7)"),
                        ("e8", "разнообразие популяций ГА vs МА (E8)")):
        p = sub.add_parser(name, help=help_)
        p.add_argument("--jobs", type=int, default=min(16, (os.cpu_count() or 2)))
    args = ap.parse_args()
    if args.cmd == "gen-e1":
        gen_e1(args.max_n)
    elif args.cmd == "e1":
        cmd_e1(args.max_n)
    elif args.cmd == "e4":
        cmd_e4(args.jobs)
    elif args.cmd == "e2":
        cmd_e2()
    elif args.cmd == "e3":
        cmd_e3(args.jobs)
    elif args.cmd == "e5":
        cmd_e5(args.jobs)
    elif args.cmd == "e6":
        cmd_e6(args.jobs)
    elif args.cmd == "e7":
        cmd_e7(args.jobs)
    elif args.cmd == "e8":
        cmd_e8(args.jobs)


if __name__ == "__main__":
    main()
