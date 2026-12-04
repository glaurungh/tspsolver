package ls

import (
	"github.com/glaurungh/tspsolver/internal/tour"
)

// eps — порог улучшения: длины — суммы округлённых расстояний, поэтому
// отрицательные дельты по модулю заведомо больше машинного эпсилон.
const eps = 1e-9

// tryTwoOpt проверяет 2-opt ход для позиций i, j (порядок не важен):
// удаляются рёбра (o[i],o[i+1]) и (o[j],o[j+1]), ставятся (o[i],o[j]) и
// (o[i+1],o[j+1]), отрезок [i+1..j] разворачивается. При улучшении ход
// применяется; если dl не nil, биты четырёх затронутых городов сбрасываются.
func tryTwoOpt(t *tour.Tour, m [][]float64, i, j int, dl []bool) bool {
	if i == j {
		return false
	}
	if i > j {
		i, j = j, i
	}
	n := t.Len()
	o := t.Order()
	a, b := o[i], o[(i+1)%n]
	c, d := o[j], o[(j+1)%n]
	if b == c || a == d {
		return false // ход вырожден (смежные рёбра / полный разворот)
	}
	delta := m[a][c] + m[b][d] - m[a][b] - m[c][d]
	if delta >= -eps {
		return false
	}
	t.ApplyTwoOpt(i, j, delta)
	if dl != nil {
		dl[a], dl[b], dl[c], dl[d] = false, false, false, false
	}
	return true
}

// TwoOptToConvergence ведёт 2-opt до локального оптимума: первое улучшение.
// neigh != nil — перебор соседей только из списка k ближайших (план §5.3),
// neigh == nil — наивный полный перебор позиций (режим для E2).
// dl != nil — don't-look биты по городам (план §5.3), dl == nil — без битов.
// Возвращает число применённых улучшающих ходов.
// progress вызывается после каждого улучшающего хода (может быть nil).
func TwoOptToConvergence(t *tour.Tour, m [][]float64, neigh [][]int32, dl []bool,
	progress func(iter int64, best float64)) int64 {
	n := t.Len()
	var moves int64
	for {
		improved := false
		for i := 0; i < n; i++ {
			city := t.Order()[i]
			if dl != nil && dl[city] {
				continue
			}
			found := false
			if neigh != nil {
				for _, b := range neigh[city] {
					if tryTwoOpt(t, m, i, int(t.Pos(b)), dl) {
						moves++
						found = true
						improved = true
						if progress != nil {
							progress(moves, t.Length())
						}
						break // позиция i теперь занята другим городом — дальше по кругу
					}
				}
			} else {
				for j := 0; j < n; j++ {
					if tryTwoOpt(t, m, i, j, dl) {
						moves++
						found = true
						improved = true
						if progress != nil {
							progress(moves, t.Length())
						}
						break
					}
				}
			}
			if !found && dl != nil {
				dl[city] = true
			}
		}
		if !improved {
			return moves
		}
	}
}
