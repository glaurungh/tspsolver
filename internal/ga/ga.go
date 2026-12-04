package ga

import (
	"fmt"
	"sort"
	"time"

	"github.com/glaurungh/tspsolver/internal/rng"
	"github.com/glaurungh/tspsolver/internal/tour"
)

// Config — гиперпараметры чистого ГА. Нули заменяются дефолтами, замороженными
// по итогам E4 (стадийный подбор на train-инстансах, план §6.4):
// pop=400, P(мутации)=0.05, P(кроссовера)=0.9, турнир k=2, элитизм 5%,
// generational; застой 1000 поколений, разнообразие каждые 10 поколений.
type Config struct {
	Population     int
	MutationP      float64
	CrossoverP     float64
	TournamentK    int
	ElitismFrac    float64 // доля элиты (generational)
	SteadyState    bool    // схема замены: false = generational
	Stagnation     int     // поколений без улучшения → стоп
	DiversityEvery int     // интервал подсчёта разнообразия
}

func (c Config) withDefaults() Config {
	if c.Population <= 0 {
		c.Population = 400
	}
	if c.MutationP <= 0 {
		c.MutationP = 0.05
	}
	if c.CrossoverP <= 0 {
		c.CrossoverP = 0.9
	}
	if c.TournamentK <= 0 {
		c.TournamentK = 2
	}
	if c.ElitismFrac <= 0 {
		c.ElitismFrac = 0.05
	}
	if c.Stagnation <= 0 {
		c.Stagnation = 1000
	}
	if c.DiversityEvery <= 0 {
		c.DiversityEvery = 10
	}
	return c
}

// Run выполняет чистый ГА (план §6.2): инициализация случайными
// перестановками, турнирный отбор, OX, мутация-инверсия, элита
// (generational) или вытеснение худшего (steady-state).
// budget > 0 обязателен: остановка по времени или по застою.
// progress вызывается каждые DiversityEvery поколений с лучшим значением
// и разнообразием (нормированное среднее попарное расстояние Хэмминга).
// Возвращает лучший порядок, длину, число поколений (iter) и вычислений
// полной длины (evals).
func Run(m [][]float64, r *rng.RNG, cfg Config, budget time.Duration,
	progress func(gen int64, best float64, diversity float64)) ([]int32, float64, int64, int64, error) {
	if budget <= 0 {
		return nil, 0, 0, 0, fmt.Errorf("ga: требуется положительный бюджет (-time-limit)")
	}
	n := len(m)
	if n == 0 {
		return nil, 0, 0, 0, fmt.Errorf("ga: пустая матрица")
	}
	cfg = cfg.withDefaults()
	deadline := time.Now().Add(budget) // часы — только бюджет (AGENTS.md §6)

	pop := make([][]int32, cfg.Population)
	lens := make([]float64, cfg.Population)
	var evals int64
	for i := range pop {
		pop[i] = r.Permutation(n)
		lens[i] = tour.Length(pop[i], m)
		evals++
	}
	bestIdx := argmin(lens)
	bestOrder := append([]int32(nil), pop[bestIdx]...)
	bestLen := lens[bestIdx]

	var gens, noImprove int64
	for time.Now().Before(deadline) {
		if cfg.SteadyState {
			// Один потомок сразу вытесняет худшего (если лучше него).
			p1, p2 := Tournament(lens, cfg.TournamentK, r), Tournament(lens, cfg.TournamentK, r)
			child := offspring(pop[p1], pop[p2], cfg, r)
			lc := tour.Length(child, m)
			evals++
			w := argmax(lens)
			if lc < lens[w] {
				pop[w], lens[w] = child, lc
			}
			gens++
		} else {
			// Generational: элита переносится, остальное — потомки.
			order := make([]int, cfg.Population)
			for i := range order {
				order[i] = i
			}
			sort.SliceStable(order, func(a, b int) bool {
				if lens[order[a]] != lens[order[b]] {
					return lens[order[a]] < lens[order[b]]
				}
				return order[a] < order[b]
			})
			elite := int(float64(cfg.Population) * cfg.ElitismFrac)
			if elite < 1 {
				elite = 1
			}
			newPop := make([][]int32, 0, cfg.Population)
			newLens := make([]float64, 0, cfg.Population)
			for i := 0; i < elite; i++ {
				newPop = append(newPop, append([]int32(nil), pop[order[i]]...))
				newLens = append(newLens, lens[order[i]])
			}
			for len(newPop) < cfg.Population {
				p1, p2 := Tournament(lens, cfg.TournamentK, r), Tournament(lens, cfg.TournamentK, r)
				child := offspring(pop[p1], pop[p2], cfg, r)
				newPop = append(newPop, child)
				newLens = append(newLens, tour.Length(child, m))
				evals++
			}
			pop, lens = newPop, newLens
			gens++
		}

		cur := argmin(lens)
		if lens[cur] < bestLen-1e-9 {
			bestLen = lens[cur]
			bestOrder = append([]int32(nil), pop[cur]...)
			noImprove = 0
		} else {
			noImprove++
		}

		if progress != nil && gens%int64(cfg.DiversityEvery) == 0 {
			progress(gens, bestLen, Diversity(pop))
		}
		if noImprove >= int64(cfg.Stagnation) {
			break // план §6.2: остановка по N поколений без улучшения
		}
	}
	return bestOrder, bestLen, gens, evals, nil
}

// offspring порождает потомка: OX с вероятностью Pc (иначе копия первого
// родителя), затем мутация-инверсия.
func offspring(a, b []int32, cfg Config, r *rng.RNG) []int32 {
	var child []int32
	if r.Float64() < cfg.CrossoverP {
		child = OrderCrossover(a, b, r)
	} else {
		child = append([]int32(nil), a...)
	}
	Mutate(child, cfg.MutationP, r)
	return child
}

// Tournament выбирает индекс родителя: k случайных особей, выигрывает
// кратчайший тур; при равных длинах — меньший индекс (детерминизм,
// независимо от порядка вытягивания). Используется и меметическим алгоритмом.
func Tournament(lens []float64, k int, r *rng.RNG) int {
	best := int(r.Next() % uint64(len(lens)))
	for i := 1; i < k; i++ {
		if c := int(r.Next() % uint64(len(lens))); lens[c] < lens[best] || (lens[c] == lens[best] && c < best) {
			best = c
		}
	}
	return best
}

// Diversity — нормированное среднее попарное расстояние Хэмминга популяции
// (план §6.3): 0 — все одинаковые, ≈1 — максимально разные.
// Используется и меметическим алгоритмом.
func Diversity(pop [][]int32) float64 {
	if len(pop) < 2 {
		return 0
	}
	total, pairs := 0.0, 0
	for i := 0; i < len(pop); i++ {
		for j := i + 1; j < len(pop); j++ {
			diff := 0
			for k := range pop[i] {
				if pop[i][k] != pop[j][k] {
					diff++
				}
			}
			total += float64(diff) / float64(len(pop[i]))
			pairs++
		}
	}
	return total / float64(pairs)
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
