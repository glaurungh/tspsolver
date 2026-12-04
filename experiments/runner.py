#!/usr/bin/env python3
"""Оркестратор экспериментов: запускает ./tsp-solver как процесс, построчно
читает JSONL со stdout и пишет CSV в results/.

Timing-прогоны — строго последовательно (plan.md §8.2): параллельность здесь
не используется вовсе. Схема единого CSV — plan.md §8.4 (params_json обязателен).

Подкоманды (каркас M1; остальные сетки добавляются вехами M2–M6):
  gen-e1 [--max-n N]   — сгенерировать случайные инстансы E1 в results/instances/
  e1 [--max-n N]       — «стена» точных алгоритмов: время и память по n → results/e1.csv
"""

import argparse
import csv
import json
import random
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOLVER = ROOT / "tsp-solver"
RESULTS = ROOT / "results"
INSTANCES = RESULTS / "instances"

E1_NS = list(range(10, 23, 2))  # 10, 12, ..., 22
E1_PER_N = 5
E1_FIELDS = ["algo", "n", "instance", "seed", "best", "time_ms", "wall_ms",
             "peak_mem_kb", "git_hash"]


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


def main():
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    p1 = sub.add_parser("gen-e1", help="сгенерировать инстансы E1")
    p1.add_argument("--max-n", type=int, default=22, help="максимальное n (24 — если хватит RAM)")
    p2 = sub.add_parser("e1", help="стена точных алгоритмов (E1)")
    p2.add_argument("--max-n", type=int, default=22, help="максимальное n (24 — если хватит RAM)")
    args = ap.parse_args()
    if args.cmd == "gen-e1":
        gen_e1(args.max_n)
    elif args.cmd == "e1":
        cmd_e1(args.max_n)


if __name__ == "__main__":
    main()
