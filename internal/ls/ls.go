package ls

import (
	"github.com/glaurungh/tspsolver/internal/tour"
)

// DefaultNeighborK — размер списка соседей по умолчанию (plan.md §5.3).
const DefaultNeighborK = 10

// Config — настройки локального поиска.
type Config struct {
	// NeighborK — размер списка соседей; 0 означает DefaultNeighborK.
	NeighborK int
}

func (c Config) withDefaults() Config {
	if c.NeighborK <= 0 {
		c.NeighborK = DefaultNeighborK
	}
	return c
}

// LocalSearch — стандартный блок проекта (plan.md §5.4): 2-opt до сходимости,
// проход Or-opt, снова 2-opt — по кругу, пока длина не перестанет убывать.
// Возвращает итоговую длину и суммарное число улучшающих ходов.
//
// progress вызывается после каждого улучшающего хода и каждого круга
// (для строк прогресса CLI; на решение не влияет).
func LocalSearch(t *tour.Tour, m [][]float64, cfg Config, progress func(iter int64, best float64)) (float64, int64) {
	cfg = cfg.withDefaults()
	neigh := NeighborLists(m, cfg.NeighborK)
	dl := make([]bool, t.Len())
	var moves int64
	for {
		before := t.Length()
		moves += TwoOptToConvergence(t, m, neigh, dl, progress)
		moves += OrOptPass(t, m, dl)
		if progress != nil {
			progress(moves, t.Length())
		}
		if !(t.Length() < before-eps) {
			return t.Length(), moves
		}
	}
}
