package ls

import (
	"github.com/glaurungh/tspsolver/internal/tour"
)

// OrOptPass делает один полный проход Or-opt (plan.md §5.4): пытается
// перенести отрезки длины 1–3 в лучшее место с сохранением порядка внутри
// отрезка; первое улучшение применяется немедленно. Дельта двухшаговая:
// вырезание (−d(p,s)−d(e,next)+d(p,next)) и вставка (d(u,s)+d(e,v)−d(u,v)).
// Возвращает число применённых ходов.
func OrOptPass(t *tour.Tour, m [][]float64, dl []bool) int64 {
	n := t.Len()
	var moves int64
	inSeg := make([]bool, n)
	for segLen := 1; segLen <= 3; segLen++ {
		if n-segLen < 2 {
			continue // между оставшимися городами вставлять некуда
		}
		for start := 0; start < n; start++ {
			o := t.Order()
			first, last := o[start], o[(start+segLen-1)%n]
			p, s := o[(start-1+n)%n], o[(start+segLen)%n]

			for k := 0; k < segLen; k++ {
				inSeg[o[(start+k)%n]] = true
			}
			// Вырезание отрезка: убираем рёбра (p,first) и (last,s), добавляем (p,s).
			cur := m[p][first] + m[last][s] - m[p][s]

			bestDelta, bestK := 0.0, -1
			bestU, bestV := int32(-1), int32(-1)
			for k := 0; k < n; k++ {
				u, v := o[k], o[(k+1)%n]
				if inSeg[u] || inSeg[v] {
					continue
				}
				if u == p && v == s {
					continue // вставка на старое место — нулевая дельта
				}
				delta := m[u][first] + m[last][v] - m[u][v] - cur
				if delta < bestDelta-eps {
					bestDelta, bestK = delta, k
					bestU, bestV = u, v
				}
			}
			for k := 0; k < segLen; k++ {
				inSeg[o[(start+k)%n]] = false
			}

			if bestK >= 0 {
				t.ApplyOrOpt(start, segLen, bestK, bestDelta)
				if dl != nil {
					dl[p], dl[first], dl[last], dl[s], dl[bestU], dl[bestV] = false, false, false, false, false, false
				}
				moves++
			}
		}
	}
	return moves
}
