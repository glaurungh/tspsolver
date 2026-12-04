package ma

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/glaurungh/tspsolver/internal/geom"
	"github.com/glaurungh/tspsolver/internal/rng"
	"github.com/glaurungh/tspsolver/internal/tour"
	"github.com/glaurungh/tspsolver/internal/tsplib"
)

func closeEnough(a, b float64) bool { return math.Abs(a-b) <= 1e-6 }

func loadMatrix(t *testing.T, name string) [][]float64 {
	t.Helper()
	in, err := tsplib.Load("../../data/" + name + ".tsp")
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	return m
}

func TestRunRequiresBudget(t *testing.T) {
	m := [][]float64{{0, 1}, {1, 0}}
	if _, _, _, _, err := Run(m, rng.New(1), Config{}, 0, nil); err == nil {
		t.Fatal("ожидалась ошибка при нулевом бюджете")
	}
}

func TestMostSimilarHandCase(t *testing.T) {
	m := make([][]float64, 5)
	for i := range m {
		m[i] = make([]float64, 5)
	}
	mk := func(o []int32) *tour.Tour {
		tr, err := tour.New(o, m)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		return tr
	}
	pop := []*tour.Tour{
		mk([]int32{0, 1, 2, 3, 4}),
		mk([]int32{4, 3, 2, 1, 0}),
		mk([]int32{0, 1, 3, 2, 4}),
	}
	// Цель совпадает с pop[0] дословно — 0 отличий.
	if got := mostSimilar([]int32{0, 1, 2, 3, 4}, pop); got != 0 {
		t.Fatalf("mostSimilar = %d, хочу 0", got)
	}
	// Цель совпадает с pop[2] (2 отличия от pop[0], 3 от pop[1]).
	if got := mostSimilar([]int32{0, 1, 3, 2, 4}, pop); got != 2 {
		t.Fatalf("mostSimilar = %d, хочу 2", got)
	}
}

func TestRunEil51(t *testing.T) {
	m := loadMatrix(t, "eil51")
	var lastDiv float64
	order, best, gens, evals, err := Run(m, rng.New(1), Config{}, 2*time.Second,
		func(gen int64, best float64, div float64) {
			if div < 0 || div > 1 {
				t.Errorf("diversity = %v вне [0,1]", div)
			}
			lastDiv = div
		})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	seen := make(map[int32]bool)
	for _, v := range order {
		if v < 0 || int(v) >= 51 || seen[v] {
			t.Fatalf("best не перестановка 0..50")
		}
		seen[v] = true
	}
	if gens == 0 || evals == 0 || best <= 0 || lastDiv == 0 {
		t.Fatalf("прогон не состоялся: gens=%d evals=%d best=%v div=%v", gens, evals, best, lastDiv)
	}
	gap := (best - 426) / 426 * 100
	t.Logf("eil51 МА: best %.0f, gap %.2f%%, поколений %d, evals %d, diversity %.3f",
		best, gap, gens, evals, lastDiv)
}

func TestRunReplaceSimilar(t *testing.T) {
	m := loadMatrix(t, "eil51")
	cfg := Config{ReplaceSimilar: true, Population: 50}
	order, best, gens, _, err := Run(m, rng.New(2), cfg, 1500*time.Millisecond, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(order) != 51 || gens == 0 || best <= 0 {
		t.Fatalf("similar-замена: прогон не валиден")
	}
}

// DoD M5 (план §10.2): eil51 = 426 в ≥ 9/10 запусков за 10 с.
// Медленный (~100 c): TSP_SLOW=1 go test ./internal/ma/ -run TestMAEil51DoD
func TestMAEil51DoD(t *testing.T) {
	if os.Getenv("TSP_SLOW") == "" {
		t.Skip("медленный DoD-тест: запускается с TSP_SLOW=1")
	}
	runDoD(t, "eil51", 426, 9)
}

// DoD M5: berlin52 = 7542 в ≥ 8/10 запусков за 10 с (медленный).
func TestMABerlin52DoD(t *testing.T) {
	if os.Getenv("TSP_SLOW") == "" {
		t.Skip("медленный DoD-тест: запускается с TSP_SLOW=1")
	}
	runDoD(t, "berlin52", 7542, 8)
}

func runDoD(t *testing.T, instance string, opt float64, minHits int) {
	t.Helper()
	m := loadMatrix(t, instance)
	hits := 0
	for seed := int64(1); seed <= 10; seed++ {
		_, final, _, _, err := Run(m, rng.New(seed), Config{}, 10*time.Second, nil)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if closeEnough(final, opt) {
			hits++
		}
		t.Logf("%s seed %d: %.0f", instance, seed, final)
	}
	t.Logf("%s: %d/10 находят %.0f", instance, hits, opt)
	if hits < minHits {
		t.Errorf("DoD M5 провален для %s: %d/10 (нужно ≥ %d)", instance, hits, minHits)
	}
}
