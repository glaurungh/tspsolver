// Package exact — точные алгоритмы: Held–Karp (ДП по битовым маскам) и
// наивный полный перебор. Оба детерминированы и работают по готовой матрице.
package exact

import (
	"fmt"
	"math"

	"github.com/glaurungh/tspsolver/internal/tour"
)

// heldKarpMaxN — потолок Held–Karp: при n = 24 таблица dp занимает ≈3.2 ГБ
// (plan.md §4.4), выше — риск OOM (план §11, грабля 8).
const heldKarpMaxN = 24

// HeldKarp решает TSP динамическим программированием по битовым маскам
// (plan.md §4). Старт фиксирован в городе 0. Возвращает порядок городов,
// длину оптимального тура и число обработанных состояний (iter).
//
// progress вызывается примерно каждые 4096 обработанных масок (для
// долгих прогонов; решение он не влияет — только индикатор).
func HeldKarp(m [][]float64, progress func(done int64)) ([]int32, float64, int64, error) {
	n := len(m)
	if n == 0 {
		return nil, 0, 0, fmt.Errorf("heldkarp: пустая матрица")
	}
	if n > heldKarpMaxN {
		return nil, 0, 0, fmt.Errorf("heldkarp: n=%d > %d — потолок памяти ДП (план §4.4)", n, heldKarpMaxN)
	}
	if n == 1 {
		return []int32{0}, 0, 1, nil
	}

	// dp[S*n+i] — минимальная длина пути из города 0, обходящая ровно множество
	// S и заканчивающаяся в городе i. Плоский слайс — одна аллокация (plan §4.7).
	size := (1 << n) * n
	dp := make([]float64, size)
	for i := range dp {
		dp[i] = math.Inf(1)
	}
	parent := make([]int8, size)
	dp[n] = 0 // dp[{0}][0] = 0 (маска 1 — город 0)

	inf := math.Inf(1)
	full := (1 << n) - 1
	var done int64

	for S := 1; S <= full; S++ {
		if S&1 == 0 {
			continue // старт всегда в городе 0 — маски без бита 0 недостижимы
		}
		base := S * n
		for i := 0; i < n; i++ {
			if S&(1<<i) == 0 {
				continue
			}
			di := dp[base+i]
			if di == inf {
				continue
			}
			for j := 1; j < n; j++ {
				if S&(1<<j) != 0 {
					continue
				}
				tgt := (S|1<<j)*n + j
				if nd := di + m[i][j]; nd < dp[tgt] {
					dp[tgt] = nd
					parent[tgt] = int8(i)
				}
			}
		}
		done++
		if progress != nil && done%4096 == 0 {
			progress(done)
		}
	}

	// Финал: замыкание тура лучшим предпоследним городом.
	best, bi := inf, -1
	for i := 1; i < n; i++ {
		if c := dp[full*n+i]; c != inf && c+m[i][0] < best {
			best = c + m[i][0]
			bi = i
		}
	}
	if bi < 0 {
		return nil, 0, done, fmt.Errorf("heldkarp: полное состояние не достигнуто")
	}

	// Восстановление маршрута назад по parent: [bi, ..., 0] → разворот.
	order := make([]int32, 0, n)
	S, cur := full, bi
	for S != 1 {
		order = append(order, int32(cur))
		p := parent[S*n+cur]
		S &^= 1 << cur
		cur = int(p)
	}
	order = append(order, 0)
	for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
		order[i], order[j] = order[j], order[i]
	}

	// Граница пакета: порядок обязан быть перестановкой (правило 4).
	if _, err := tour.New(order, m); err != nil {
		return nil, 0, done, err
	}
	return order, best, done, nil
}
