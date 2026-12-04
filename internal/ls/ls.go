package ls

import (
	"github.com/glaurungh/tspsolver/internal/tour"
)

// DefaultNeighborK — размер списка соседей по умолчанию (plan.md §5.3).
const DefaultNeighborK = 10

// Config — настройки локального поиска. Булевы флаги вызывающий задаёт
// явно (для экспериментов E2/E3/E5: наивный / +соседи / +don't-look /
// только построение); DefaultConfig() даёт полную конфигурацию плана §5.4.
type Config struct {
	// NeighborK — размер списка соседей; 0 означает DefaultNeighborK.
	NeighborK    int
	UseTwoOpt    bool // фаза 2-opt
	UseNeighbors bool // списки соседей (иначе наивный полный перебор позиций)
	UseDontLook  bool // don't-look биты
	UseOrOpt     bool // фаза Or-opt
}

// DefaultConfig — полная конфигурация: 2-opt + Or-opt, соседи k=10, don't-look.
func DefaultConfig() Config {
	return Config{
		NeighborK:    DefaultNeighborK,
		UseTwoOpt:    true,
		UseNeighbors: true,
		UseDontLook:  true,
		UseOrOpt:     true,
	}
}

func (c Config) withDefaults() Config {
	if c.NeighborK <= 0 {
		c.NeighborK = DefaultNeighborK
	}
	return c
}

// LocalSearch — стандартный блок проекта (plan.md §5.4): 2-opt до сходимости,
// проход Or-opt, снова 2-opt — по кругу, пока длина не перестанет убывать.
// Фазы включаются флагами Config (эксперименты E2/E3/E5); при выключенных
// фазах соответствующие шаги пропускаются.
// Возвращает итоговую длину и суммарное число улучшающих ходов.
//
// progress вызывается после каждого улучшающего хода и каждого круга
// (для строк прогресса CLI; на решение не влияет).
func LocalSearch(t *tour.Tour, m [][]float64, cfg Config, progress func(iter int64, best float64)) (float64, int64) {
	cfg = cfg.withDefaults()
	var neigh [][]int32
	var dl []bool
	if cfg.UseNeighbors {
		neigh = NeighborLists(m, cfg.NeighborK)
	}
	if cfg.UseDontLook {
		dl = make([]bool, t.Len())
	}
	var moves int64
	for {
		before := t.Length()
		if cfg.UseTwoOpt {
			moves += TwoOptToConvergence(t, m, neigh, dl, progress)
		}
		if cfg.UseOrOpt {
			moves += OrOptPass(t, m, dl)
		}
		if progress != nil {
			progress(moves, t.Length())
		}
		if !(t.Length() < before-eps) {
			return t.Length(), moves
		}
	}
}
