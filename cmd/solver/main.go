// Команда tsp-solver: один запуск — один алгоритм (правило 2), результат —
// JSON Lines на stdout (Приложение B plan.md). Диагностика — только stderr.
//
// На вехе M0 пайплайн печатает валидный протокол для тривиального тура
// (идентичная перестановка 0..n-1): алгоритмы подключаются вехами M1–M5.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/glaurungh/tspsolver/internal/exact"
	"github.com/glaurungh/tspsolver/internal/ga"
	"github.com/glaurungh/tspsolver/internal/geom"
	"github.com/glaurungh/tspsolver/internal/ls"
	"github.com/glaurungh/tspsolver/internal/ma"
	"github.com/glaurungh/tspsolver/internal/rng"
	"github.com/glaurungh/tspsolver/internal/tour"
	"github.com/glaurungh/tspsolver/internal/tsplib"
)

// algoNames — допустимые значения -algo (порядок фиксирован для сообщений).
var algoNames = []string{"exact", "bruteforce", "ls", "ils", "ga", "ma"}

// metaLine — первая строка протокола.
type metaLine struct {
	Type     string         `json:"type"`
	Algo     string         `json:"algo"`
	Instance string         `json:"instance"`
	Seed     int64          `json:"seed"`
	N        int            `json:"n"`
	BudgetMS int64          `json:"budget_ms"`
	Params   map[string]any `json:"params"`
}

// resultLine — итоговая строка протокола (всегда последняя).
type resultLine struct {
	Type         string         `json:"type"`
	Algo         string         `json:"algo"`
	Instance     string         `json:"instance"`
	Seed         int64          `json:"seed"`
	Best         float64        `json:"best"`
	Opt          int64          `json:"opt"`
	GapPct       float64        `json:"gap_pct"`
	Tour         []int32        `json:"tour"`
	TimeToBestMS int64          `json:"time_to_best_ms"`
	ElapsedMS    int64          `json:"elapsed_ms"`
	Evals        int64          `json:"evals"`
	Iters        int64          `json:"iters"`
	Params       map[string]any `json:"params"`
	GitHash      string         `json:"git_hash"`
}

// progressLine — строка прогресса (только при -progress). Для популяционных
// алгоритмов (ga/ma) добавляется diversity — расширения протокола только
// добавлением полей (AGENTS.md §9), omitempty у точных и ls/ils.
type progressLine struct {
	Type      string   `json:"type"`
	Iter      int64    `json:"iter"`
	Best      float64  `json:"best"`
	ElapsedMS int64    `json:"elapsed_ms"`
	Diversity *float64 `json:"diversity,omitempty"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "tsp-solver:", err)
		os.Exit(1)
	}
}

// run разбирает флаги, грузит инстанс и печатает протокол в out.
// Вынесена из main для тестируемости.
func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("tsp-solver", flag.ContinueOnError)
	algo := fs.String("algo", "", "алгоритм: "+strings.Join(algoNames, "|"))
	instance := fs.String("instance", "", "путь к .tsp-файлу")
	seed := fs.Int64("seed", 0, "зерно ГПСЧ (обязателен)")
	timeLimit := fs.Duration("time-limit", 0, "бюджет времени эвристик (exact игнорирует)")
	takeFirst := fs.Int("take-first", 0, "взять первые k городов (0 = все)")
	progress := fs.Bool("progress", false, "печатать строки прогресса")
	params := fs.String("params", "{}", "JSON с гиперпараметрами")
	if err := fs.Parse(args); err != nil {
		return err
	}

	provided := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { provided[f.Name] = true })
	switch {
	case !provided["algo"]:
		return fmt.Errorf("укажите -algo (%s)", strings.Join(algoNames, "|"))
	case !provided["instance"]:
		return fmt.Errorf("укажите -instance")
	case !provided["seed"]:
		return fmt.Errorf("укажите -seed — воспроизводимость обязательна")
	}
	if !validAlgo(*algo) {
		return fmt.Errorf("неизвестный -algo %q (допустимо: %s)", *algo, strings.Join(algoNames, "|"))
	}

	var hyper map[string]any
	if err := json.Unmarshal([]byte(*params), &hyper); err != nil {
		return fmt.Errorf("-params: %w", err)
	}

	name := tsplib.InstanceName(*instance)
	inst, err := tsplib.Load(*instance)
	if err != nil {
		return err
	}
	if *takeFirst > 0 {
		if inst, err = inst.TakeFirst(*takeFirst); err != nil {
			return err
		}
	}
	m, err := geom.Matrix(inst.Coords, inst.EdgeWeightType)
	if err != nil {
		return err
	}

	start := time.Now() // часы — только тайминги протокола и бюджет, не решения (AGENTS.md §6)

	// Прогресс: точные — раз в секунду (plan.md §4.7), эвристики — ≈250 мс (Прил. B).
	var progressFn func(iter int64, best float64, diversity *float64)
	if *progress {
		interval := 250 * time.Millisecond
		if *algo == "exact" || *algo == "bruteforce" {
			interval = time.Second
		}
		last := time.Time{}
		progressFn = func(iter int64, best float64, diversity *float64) {
			now := time.Now()
			if now.Sub(last) < interval {
				return
			}
			last = now
			_ = emit(out, progressLine{Type: "progress", Iter: iter, Best: best, ElapsedMS: now.Sub(start).Milliseconds(), Diversity: diversity})
		}
	}
	var exactProgress func(int64)
	var pairProgress func(int64, float64)
	if progressFn != nil {
		exactProgress = func(done int64) { progressFn(done, 0, nil) } // у точных нет incumbent до конца
		pairProgress = func(iter int64, best float64) { progressFn(iter, best, nil) }
	}

	var order []int32
	var best float64
	var iters, evals int64
	switch *algo {
	case "exact":
		order, best, iters, err = exact.HeldKarp(m, exactProgress)
		if err != nil {
			return err
		}
		evals = 1 // полная длина тура считается один раз на финале
	case "bruteforce":
		order, best, iters, err = exact.Bruteforce(m, exactProgress)
		if err != nil {
			return err
		}
		evals = iters // каждая перестановка — одно вычисление длины
	case "ls":
		r := rng.New(*seed)
		tr, terr := initialTour(inst, m, hyper, r)
		if terr != nil {
			return terr
		}
		lsCfg, aerr := lsCfgFromParams(hyper)
		if aerr != nil {
			return aerr
		}
		length, moves := ls.LocalSearch(tr, m, lsCfg, pairProgress)
		order, best, iters, evals = tr.Order(), length, moves, 1
	case "ils":
		if *timeLimit <= 0 {
			return fmt.Errorf("ils требует положительный -time-limit (например, -time-limit 10s)")
		}
		r := rng.New(*seed)
		tr, terr := initialTour(inst, m, hyper, r)
		if terr != nil {
			return terr
		}
		lsCfg, aerr := lsCfgFromParams(hyper)
		if aerr != nil {
			return aerr
		}
		ls.LocalSearch(tr, m, lsCfg, nil)
		ord, bestLen, iter, ilErr := ls.ILS(tr, m, r, lsCfg, *timeLimit, pairProgress)
		if ilErr != nil {
			return ilErr
		}
		order, best, iters, evals = ord, bestLen, iter, iter+1
	case "ga":
		if *timeLimit <= 0 {
			return fmt.Errorf("ga требует положительный -time-limit (например, -time-limit 10s)")
		}
		cfg := ga.Config{
			Population:  optInt(hyper, "pop", 0),
			MutationP:   optFloat(hyper, "pm", 0),
			CrossoverP:  optFloat(hyper, "pc", 0),
			TournamentK: optInt(hyper, "k", 0),
			ElitismFrac: optFloat(hyper, "elitism", 0),
			SteadyState: optString(hyper, "replacement", "generational") == "steady-state",
			Stagnation:  optInt(hyper, "stagnation", 0),
		}
		var gaProgress func(int64, float64, float64)
		if progressFn != nil {
			gaProgress = func(gen int64, bestLen float64, div float64) {
				d := div
				progressFn(gen, bestLen, &d)
			}
		}
		ord, bestLen, gens, ev, gaErr := ga.Run(m, rng.New(*seed), cfg, *timeLimit, gaProgress)
		if gaErr != nil {
			return gaErr
		}
		order, best, iters, evals = ord, bestLen, gens, ev
	case "ma":
		if *timeLimit <= 0 {
			return fmt.Errorf("ma требует положительный -time-limit (например, -time-limit 10s)")
		}
		cfg := ma.Config{
			Population:     optInt(hyper, "pop", 0),
			MutationP:      optFloat(hyper, "pm", 0),
			CrossoverP:     optFloat(hyper, "pc", 0),
			TournamentK:    optInt(hyper, "k", 0),
			Stagnation:     optInt(hyper, "stagnation", 0),
			RestartFrac:    optFloat(hyper, "restart_frac", 0),
			ReplaceSimilar: optString(hyper, "replacement", "worst") == "similar",
			NeighborK:      optInt(hyper, "neighbor_k", 0),
		}
		oropt := optBool(hyper, "oropt", true)
		cfg.OrOpt = &oropt
		var maProgress func(int64, float64, float64)
		if progressFn != nil {
			maProgress = func(gen int64, bestLen float64, div float64) {
				d := div
				progressFn(gen, bestLen, &d)
			}
		}
		ord, bestLen, gens, ev, maErr := ma.Run(m, rng.New(*seed), cfg, *timeLimit, maProgress)
		if maErr != nil {
			return maErr
		}
		order, best, iters, evals = ord, bestLen, gens, ev
	default:
		return fmt.Errorf("неизвестный -algo %q (допустимо: %s)", *algo, strings.Join(algoNames, "|"))
	}
	// Граница: порядок любого алгоритма обязан быть корректной перестановкой (правило 4).
	t, err := tour.New(order, m)
	if err != nil {
		return err
	}
	elapsedMS := time.Since(start).Milliseconds()

	opt := tsplib.Optimum(name)
	gap := -1.0
	if opt > 0 {
		gap = (best - float64(opt)) / float64(opt) * 100
	}

	if err := emit(out, metaLine{
		Type:     "meta",
		Algo:     *algo,
		Instance: name,
		Seed:     *seed,
		N:        inst.Dimension,
		BudgetMS: (*timeLimit).Milliseconds(),
		Params:   hyper,
	}); err != nil {
		return err
	}
	return emit(out, resultLine{
		Type:         "result",
		Algo:         *algo,
		Instance:     name,
		Seed:         *seed,
		Best:         best,
		Opt:          opt,
		GapPct:       gap,
		Tour:         t.Order(),
		TimeToBestMS: elapsedMS, // точные и каркас: результат готов к моменту конца
		ElapsedMS:    elapsedMS,
		Evals:        evals,
		Iters:        iters,
		Params:       hyper,
		GitHash:      gitHash(),
	})
}

// validAlgo проверяет имя алгоритма.
func validAlgo(s string) bool {
	for _, a := range algoNames {
		if a == s {
			return true
		}
	}
	return false
}

// optInt достаёт целочисленный гиперпараметр из -params (JSON-числа — float64).
func optInt(hyper map[string]any, key string, def int) int {
	if v, ok := hyper[key].(float64); ok {
		return int(v)
	}
	return def
}

// optFloat достаёт дробный гиперпараметр из -params.
func optFloat(hyper map[string]any, key string, def float64) float64 {
	if v, ok := hyper[key].(float64); ok {
		return v
	}
	return def
}

// optBool достаёт булев гиперпараметр из -params.
func optBool(hyper map[string]any, key string, def bool) bool {
	if v, ok := hyper[key].(bool); ok {
		return v
	}
	return def
}

// lsCfgFromParams собирает конфиг LS из -params (план §8.3, E2/E3/E5):
// accel = full (дефолт) | neighbors (без don't-look) | naive (полный
// перебор без ускорений) | none (только построение тура, для строки NN);
// oropt = вкл/выкл фазы Or-opt.
func lsCfgFromParams(hyper map[string]any) (ls.Config, error) {
	cfg := ls.Config{
		NeighborK: optInt(hyper, "neighbor_k", 0),
		UseOrOpt:  optBool(hyper, "oropt", true),
	}
	switch optString(hyper, "accel", "full") {
	case "full":
		cfg.UseTwoOpt, cfg.UseNeighbors, cfg.UseDontLook = true, true, true
	case "neighbors":
		cfg.UseTwoOpt, cfg.UseNeighbors, cfg.UseDontLook = true, true, false
	case "naive":
		cfg.UseTwoOpt, cfg.UseNeighbors, cfg.UseDontLook = true, false, false
	case "none":
		cfg.UseTwoOpt, cfg.UseNeighbors, cfg.UseDontLook = false, false, false
	default:
		return cfg, fmt.Errorf("неизвестный -params accel=%q (full|neighbors|naive|none)",
			optString(hyper, "accel", ""))
	}
	return cfg, nil
}

// optString достаёт строковый гиперпараметр из -params.
func optString(hyper map[string]any, key, def string) string {
	if v, ok := hyper[key].(string); ok {
		return v
	}
	return def
}

// initialTour строит стартовый тур: случайная перестановка (дефолт) или жадный
// «ближайший сосед» — plan.md §5.6, ключ -params start=greedy (для E3).
func initialTour(inst *tsplib.Instance, m [][]float64, hyper map[string]any, r *rng.RNG) (*tour.Tour, error) {
	var order []int32
	mode := optString(hyper, "start", "random")
	switch mode {
	case "greedy":
		order = ls.NearestNeighbor(m)
	case "random":
		order = r.Permutation(inst.Dimension)
	default:
		return nil, fmt.Errorf("неизвестный -params start=%q (допустимо: random, greedy)", mode)
	}
	return tour.New(order, m)
}

// emit печатает одну строку протокола: JSON + перевод строки.
func emit(out io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	_, err = fmt.Fprintln(out, string(b))
	return err
}

// gitHash возвращает хеш коммита сборки (vcs.revision) или "unknown".
func gitHash() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" {
				return s.Value
			}
		}
	}
	return "unknown"
}
