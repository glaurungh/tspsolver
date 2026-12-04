package ls

import "math"

// NearestNeighbor строит жадный тур «ближайший сосед» из города 0
// (план §5.6, constructive heuristic для сравнения стартов в E3).
// При равных расстояниях выбирает город с меньшим номером — детерминированно.
func NearestNeighbor(m [][]float64) []int32 {
	n := len(m)
	order := make([]int32, n)
	used := make([]bool, n)
	cur := int32(0)
	order[0] = 0
	used[0] = true
	for i := 1; i < n; i++ {
		best, bd := int32(-1), math.Inf(1)
		for j := 0; j < n; j++ {
			if !used[j] && m[cur][j] < bd {
				bd, best = m[cur][j], int32(j)
			}
		}
		order[i] = best
		used[best] = true
		cur = best
	}
	return order
}
