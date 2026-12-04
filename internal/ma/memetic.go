// Package ma — меметический алгоритм (план §7): ГА, в котором каждый
// свежий потомок «обучается» локальным поиском (2-opt+Or-opt). Популяция
// живёт в пространстве локальных оптимумов; родители не реоптимизируются.
package ma

import (
	"fmt"
	"sort"
	"time"

	"github.com/glaurungh/tspsolver/internal/ga"
	"github.com/glaurungh/tspsolver/internal/ls"
	"github.com/glaurungh/tspsolver/internal/rng"
	"github.com/glaurungh/tspsolver/internal/tour"
)

// Config — параметры МА (план §7.3). Нули заменяются дефолтами.
// Гипергиперпараметры ГА наследуются от замороженного конфига E4 (§7.2 п.4),
// кроме P(мутации) — 0.15, выше ГА: LS давит разнообразие сильнее.
type Config struct {
	Population     int     // 400 (наследие E4)
	MutationP      float64 // 0.15
	CrossoverP     float64 // 0.9
	TournamentK    int     // 2
	Stagnation     int     // 50 поколений без улучшения → перезапуск
	RestartFrac    float64 // 0.30 — доля худших при перезапуске
	ReplaceSimilar bool    // false = замена худшего, true = наиболее похожего (A/B, E7)
	NeighborK      int     // интенсивность LS (0 → 10, полный 2-opt+Or-opt)
	OrOpt          *bool   // nil = Or-opt включён (дефолт); false = без Or-opt (абляция E7)
	DiversityEvery int     // интервал мониторинга разнообразия
}

func (c Config) withDefaults() Config {
	if c.Population <= 0 {
		c.Population = 400
	}
	if c.MutationP <= 0 {
		c.MutationP = 0.15
	}
	if c.CrossoverP <= 0 {
		c.CrossoverP = 0.9
	}
	if c.TournamentK <= 0 {
		c.TournamentK = 2
	}
	if c.Stagnation <= 0 {
		c.Stagnation = 50
	}
	if c.RestartFrac <= 0 || c.RestartFrac >= 1 {
		c.RestartFrac = 0.30
	}
	if c.NeighborK <= 0 {
		c.NeighborK = ls.DefaultNeighborK
	}
	if c.DiversityEvery <= 0 {
		c.DiversityEvery = 10
	}
	return c
}

// Run выполняет меметический алгоритм (план §7.2):
// популяция случайных перестановок → LS у каждой; цикл: турнирный отбор →
// OX → инверсия (Pм) → LS ТОЛЬКО потомка → замена худшего или наиболее
// похожего; анти-застой: перезапуск худших 30% свежими случайными + LS
// (лучший слот не перезапускается; глобальный best хранится отдельно).
// budget > 0 обязателен. Возвращает лучший порядок, длину, число поколений
// (iter) и вычислений полной длины (evals).
func Run(m [][]float64, r *rng.RNG, cfg Config, budget time.Duration,
	progress func(gen int64, best float64, diversity float64)) ([]int32, float64, int64, int64, error) {
	if budget <= 0 {
		return nil, 0, 0, 0, fmt.Errorf("ma: требуется положительный бюджет (-time-limit)")
	}
	n := len(m)
	if n == 0 {
		return nil, 0, 0, 0, fmt.Errorf("ma: пустая матрица")
	}
	cfg = cfg.withDefaults()
	deadline := time.Now().Add(budget) // часы — только бюджет (AGENTS.md §6)
	useOrOpt := cfg.OrOpt == nil || *cfg.OrOpt
	lsCfg := ls.Config{
		NeighborK:    cfg.NeighborK,
		UseTwoOpt:    true,
		UseNeighbors: true,
		UseDontLook:  true,
		UseOrOpt:     useOrOpt,
	}

	// Инициализация: случайные перестановки, каждая — до локального оптимума.
	pop := make([]*tour.Tour, cfg.Population)
	lens := make([]float64, cfg.Population)
	var evals int64
	for i := range pop {
		tr, err := tour.New(r.Permutation(n), m)
		if err != nil {
			return nil, 0, 0, 0, err
		}
		ls.LocalSearch(tr, m, lsCfg, nil)
		pop[i], lens[i] = tr, tr.Length()
		evals++
	}
	best, bestLen := pop[argmin(lens)], lens[argmin(lens)]

	var gens, noImprove int64
	for time.Now().Before(deadline) {
		gens++
		p1 := ga.Tournament(lens, cfg.TournamentK, r)
		p2 := ga.Tournament(lens, cfg.TournamentK, r)
		childOrder := ga.OrderCrossover(pop[p1].Order(), pop[p2].Order(), r)
		ga.Mutate(childOrder, cfg.MutationP, r)
		child, err := tour.New(childOrder, m)
		if err != nil {
			return nil, 0, 0, 0, err
		}
		ls.LocalSearch(child, m, lsCfg, nil) // ТОЛЬКО потомок: родители уже оптимумы (грабля №5)
		cl := child.Length()
		evals++

		// Замена: худшего или наиболее похожего на потомка (план §7.2 п.2).
		w := 0
		if cfg.ReplaceSimilar {
			w = mostSimilar(child.Order(), pop)
		} else {
			w = argmax(lens)
		}
		pop[w], lens[w] = child, cl

		if cl < bestLen-1e-9 {
			best, bestLen = child, cl
			noImprove = 0
		} else {
			noImprove++
		}

		// Анти-застой: перезапуск худших 30% (план §7.2 п.3).
		if noImprove >= int64(cfg.Stagnation) {
			restartWorst(pop, lens, m, r, cfg.RestartFrac, lsCfg, &evals)
			noImprove = 0
		}

		if progress != nil && gens%int64(cfg.DiversityEvery) == 0 {
			orders := make([][]int32, len(pop))
			for i := range pop {
				orders[i] = pop[i].Order()
			}
			progress(gens, bestLen, ga.Diversity(orders))
		}
	}
	return best.Order(), bestLen, gens, evals, nil
}

// mostSimilar возвращает индекс особи, минимально отличающейся от order
// (расстояние Хэмминга; при равенстве — меньший индекс).
func mostSimilar(order []int32, pop []*tour.Tour) int {
	best, bestDiff := 0, -1
	for i, tr := range pop {
		diff := 0
		for k := range order {
			if tr.Order()[k] != order[k] {
				diff++
			}
		}
		if bestDiff < 0 || diff < bestDiff {
			best, bestDiff = i, diff
		}
	}
	return best
}

// restartWorst заменяет долю frac худших особей свежими случайными турами с LS,
// не трогая слот лучшей особи популяции (план §7.2 п.3).
func restartWorst(pop []*tour.Tour, lens []float64, m [][]float64, r *rng.RNG,
	frac float64, lsCfg ls.Config, evals *int64) {
	order := make([]int, len(pop))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { // по убыванию длины
		if lens[order[a]] != lens[order[b]] {
			return lens[order[a]] > lens[order[b]]
		}
		return order[a] < order[b]
	})
	bestSlot := argmin(lens)
	restart := int(float64(len(pop)) * frac)
	for _, idx := range order {
		if restart == 0 {
			break
		}
		if idx == bestSlot {
			continue // слот лучшего не трогаем
		}
		tr, err := tour.New(r.Permutation(len(m)), m)
		if err != nil {
			return
		}
		ls.LocalSearch(tr, m, lsCfg, nil)
		pop[idx], lens[idx] = tr, tr.Length()
		*evals++
		restart--
	}
}

func argmin(v []float64) int {
	b := 0
	for i := 1; i < len(v); i++ {
		if v[i] < v[b] {
			b = i
		}
	}
	return b
}

func argmax(v []float64) int {
	b := 0
	for i := 1; i < len(v); i++ {
		if v[i] > v[b] {
			b = i
		}
	}
	return b
}
