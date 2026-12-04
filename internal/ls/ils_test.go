package ls

import (
	"os"
	"testing"
	"time"

	"github.com/glaurungh/tspsolver/internal/geom"
	"github.com/glaurungh/tspsolver/internal/rng"
	"github.com/glaurungh/tspsolver/internal/tour"
	"github.com/glaurungh/tspsolver/internal/tsplib"
)

func slowEnabled() bool { return os.Getenv("TSP_SLOW") != "" }

// edgeKey — каноническое ребро (симметричное) для сравнения множеств рёбер.
func edgeKey(a, b int32) uint64 {
	if a > b {
		a, b = b, a
	}
	return uint64(a)<<32 | uint64(b)
}

func edgeSet(order []int32) map[uint64]bool {
	n := len(order)
	s := make(map[uint64]bool, n)
	for i := 0; i < n; i++ {
		s[edgeKey(order[i], order[(i+1)%n])] = true
	}
	return s
}

// Property: двойной мост сохраняет перестановку и меняет ровно 4 ребра —
// нестандартный 4-opt (plan.md §5.5, свойство 1).
func TestDoubleBridgeChangesFourEdges(t *testing.T) {
	for _, n := range []int{10, 30, 52} {
		for seed := int64(1); seed <= 20; seed++ {
			r := rng.New(seed)
			order := r.Permutation(n)
			got, err := DoubleBridgeOrder(order, r)
			if err != nil {
				t.Fatalf("n=%d seed=%d: %v", n, seed, err)
			}
			if _, err := tour.New(got, randomSymMatrix(rng.New(seed), n)); err != nil {
				t.Fatalf("n=%d seed=%d: результат не перестановка: %v", n, seed, err)
			}
			old, neu := edgeSet(order), edgeSet(got)
			removed, added := 0, 0
			for e := range old {
				if !neu[e] {
					removed++
				}
			}
			for e := range neu {
				if !old[e] {
					added++
				}
			}
			if removed != 4 || added != 4 {
				t.Fatalf("n=%d seed=%d: changed edges removed=%d added=%d, хочу 4/4", n, seed, removed, added)
			}
		}
	}
}

func TestILSRequiresBudget(t *testing.T) {
	m := randomSymMatrix(rng.New(1), 10)
	tr, err := tour.New(rng.New(1).Permutation(10), m)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, _, _, err := ILS(tr, m, rng.New(2), DefaultConfig(), 0, nil); err == nil {
		t.Fatal("ожидалась ошибка при нулевом бюджете")
	}
}

// ILS принимает только улучшения: финал не хуже исходного локального оптимума.
func TestILSImprovesOrEqual(t *testing.T) {
	in, err := tsplib.Load("../../data/eil51.tsp")
	if err != nil {
		t.Fatalf("eil51: %v", err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	tr, err := tour.New(rng.New(7).Permutation(51), m)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	base, _ := LocalSearch(tr, m, DefaultConfig(), nil)
	_, final, iters, err := ILS(tr, m, rng.New(8), DefaultConfig(), 2*time.Second, nil)
	if err != nil {
		t.Fatalf("ILS: %v", err)
	}
	if iters == 0 {
		t.Fatal("за 2 с не было ни одной пертурбации")
	}
	if final > base+1e-9 {
		t.Fatalf("ILS ухудшил результат: %v → %v", base, final)
	}
	t.Logf("eil51: LS %.0f → ILS %.0f за %d пертурбаций", base, final, iters)
}

// DoD M3 (AGENTS.md §11, план §10.2): eil51 = 426 в ≥ 8 из 10 запусков за 10 с.
// Медленный (~100 с): TSP_SLOW=1 go test ./internal/ls/ -run TestILSEil51DoD
func TestILSEil51DoD(t *testing.T) {
	if !slowEnabled() {
		t.Skip("медленный DoD-тест: запускается с TSP_SLOW=1")
	}
	in, err := tsplib.Load("../../data/eil51.tsp")
	if err != nil {
		t.Fatalf("eil51: %v", err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	const opt = 426.0
	hits := 0
	for seed := int64(1); seed <= 10; seed++ {
		tr, err := tour.New(rng.New(seed).Permutation(51), m)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		LocalSearch(tr, m, DefaultConfig(), nil)
		_, final, _, err := ILS(tr, m, rng.New(seed*1000), DefaultConfig(), 10*time.Second, nil)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if closeEnough(final, opt) {
			hits++
		}
		t.Logf("seed %d: %.0f", seed, final)
	}
	t.Logf("итог: %d/10 находят 426", hits)
	if hits < 8 {
		t.Errorf("DoD M3 провален: %d/10 (нужно ≥ 8)", hits)
	}
}
