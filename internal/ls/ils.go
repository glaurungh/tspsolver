package ls

import (
	"fmt"
	"time"

	"github.com/glaurungh/tspsolver/internal/rng"
	"github.com/glaurungh/tspsolver/internal/tour"
)

// DoubleBridgeOrder возвращает порядок с переставленными средними блоками —
// двойной мост (plan.md §5.5): A B C D → A D C B по трём точкам разреза
// 1 ≤ p1 < p2 < p3 ≤ n-1. Это нестандартный 4-opt ход: ни один 2-opt ход
// не может его отменить, при этом меняются ровно 4 ребра.
func DoubleBridgeOrder(order []int32, r *rng.RNG) ([]int32, error) {
	n := len(order)
	if n < 4 {
		return nil, fmt.Errorf("double bridge: нужно n ≥ 4, есть %d", n)
	}
	var p1, p2, p3 int
	for attempts := 0; ; attempts++ {
		p1, p2, p3 = threeCuts(n, r)
		// Четыре старых ребра и четыре новых; ход честный 4-opt, только если
		// ни одно новое ребро не совпало со старым. Совпадения возможны при
		// разрезах у границ круга или подряд идущих разрезах — перевыборка.
		old := [4][2]int{{p1 - 1, p1}, {p2 - 1, p2}, {p3 - 1, p3}, {n - 1, 0}}
		neu := [4][2]int{{p1 - 1, p3}, {n - 1, p2}, {p3 - 1, p1}, {p2 - 1, 0}}
		degenerate := false
		for _, e := range neu {
			for _, o := range old {
				if sameEdge(e, o) {
					degenerate = true
					break
				}
			}
			if degenerate {
				break
			}
		}
		if !degenerate || attempts >= 64 {
			// Fallback для крошечных n (n=4 неразрешимо в принципе): слабая
			// пертурбация лучше зацикливания.
			break
		}
	}
	out := make([]int32, 0, n)
	out = append(out, order[:p1]...)   // A
	out = append(out, order[p3:]...)   // D
	out = append(out, order[p2:p3]...) // C
	out = append(out, order[p1:p2]...) // B
	return out, nil
}

// sameEdge сравнивает рёбра без учёта направления.
func sameEdge(a, b [2]int) bool {
	return (a[0] == b[0] && a[1] == b[1]) || (a[0] == b[1] && a[1] == b[0])
}

// threeCuts выбирает три различные точки разреза из 1..n-1 (по возрастанию).
func threeCuts(n int, r *rng.RNG) (int, int, int) {
	// Частичная выборка Фишера–Ятеса: три первых элемента перемешанного пула.
	pool := make([]int, n-1)
	for i := range pool {
		pool[i] = i + 1
	}
	for i := 0; i < 3; i++ {
		j := i + int(r.Next()%uint64(len(pool)-i))
		pool[i], pool[j] = pool[j], pool[i]
	}
	p1, p2, p3 := pool[0], pool[1], pool[2]
	if p1 > p2 {
		p1, p2 = p2, p1
	}
	if p2 > p3 {
		p2, p3 = p3, p2
	}
	if p1 > p2 {
		p1, p2 = p2, p1
	}
	return p1, p2, p3
}

// ILS — iterated local search (plan.md §5.5): пертурбация двойным мостом
// лучшего найденного тура, локальный поиск кандидата, принятие только
// улучшений. start обязан быть локальным оптимумом. budget > 0 обязателен:
// ILS останавливается только по времени. Возвращает лучший порядок, длину
// и число пертурбаций (iter).
//
// ГПСЧ используется полностью детерминированно; число итераций зависит от
// скорости машины, т.к. бюджет — астрономическое время (plan.md §8.2 п.2).
func ILS(start *tour.Tour, m [][]float64, r *rng.RNG, cfg Config,
	budget time.Duration, progress func(iter int64, best float64)) ([]int32, float64, int64, error) {
	if budget <= 0 {
		return nil, 0, 0, fmt.Errorf("ils: требуется положительный бюджет (-time-limit)")
	}
	deadline := time.Now().Add(budget) // часы — только бюджет (AGENTS.md §6)
	best := start
	bestLen := start.Length()
	var iter int64
	for time.Now().Before(deadline) {
		cand, err := DoubleBridgeOrder(best.Order(), r)
		if err != nil {
			return nil, 0, iter, err
		}
		tr, err := tour.New(cand, m)
		if err != nil {
			return nil, 0, iter, err
		}
		LocalSearch(tr, m, cfg, nil)
		if tr.Length() < bestLen-eps {
			best, bestLen = tr, tr.Length()
		}
		iter++
		if progress != nil {
			progress(iter, bestLen)
		}
	}
	return best.Order(), bestLen, iter, nil
}
