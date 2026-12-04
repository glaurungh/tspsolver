// Package ls — локальный поиск: 2-opt, Or-opt, списки соседей, don't-look
// биты, жадный старт «ближайший сосед» и ILS (веха M3).
// Все ходы работают по готовой матрице расстояний (AGENTS.md §4 правило 5).
package ls

import (
	"sort"
)

// NeighborLists возвращает для каждого города k ближайших соседей.
// Порядок внутри списка — по возрастанию расстояния; при равных — по номеру
// города (детерминизм по умолчанию, AGENTS.md §6).
func NeighborLists(m [][]float64, k int) [][]int32 {
	n := len(m)
	if k > n-1 {
		k = n - 1
	}
	if k < 0 {
		k = 0
	}
	lists := make([][]int32, n)
	others := make([]int32, n-1)
	for i := 0; i < n; i++ {
		pos := 0
		for j := 0; j < n; j++ {
			if j != i {
				others[pos] = int32(j)
				pos++
			}
		}
		// Компаратор — строгий полный порядок: расстояние, затем номер города.
		sort.Slice(others, func(a, b int) bool {
			x, y := others[a], others[b]
			if m[i][x] != m[i][y] {
				return m[i][x] < m[i][y]
			}
			return x < y
		})
		lists[i] = append([]int32(nil), others[:k]...)
	}
	return lists
}
