package ls

import (
	"math"
	"testing"
	"time"

	"github.com/glaurungh/tspsolver/internal/geom"
	"github.com/glaurungh/tspsolver/internal/rng"
	"github.com/glaurungh/tspsolver/internal/tour"
	"github.com/glaurungh/tspsolver/internal/tsplib"
)

func closeEnough(a, b float64) bool { return math.Abs(a-b) <= 1e-6 }

func randomSymMatrix(r *rng.RNG, n int) [][]float64 {
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := float64(1 + r.Next()%1000)
			m[i][j], m[j][i] = d, d
		}
	}
	return m
}

func TestNeighborLists(t *testing.T) {
	m := [][]float64{
		{0, 5, 2, 2},
		{5, 0, 3, 9},
		{2, 3, 0, 4},
		{2, 9, 4, 0},
	}
	lists := NeighborLists(m, 2)
	if len(lists[0]) != 2 || lists[0][0] != 2 || lists[0][1] != 3 {
		t.Errorf("lists[0] = %v, хочу [2 3] (при равных дистанциях — меньший номер)", lists[0])
	}
	if lists[1][0] != 2 || lists[1][1] != 0 {
		t.Errorf("lists[1] = %v, хочу [2 0]", lists[1])
	}
	full := NeighborLists(m, 10)
	if len(full[2]) != 3 {
		t.Errorf("k больше n-1 не обрезан: %v", full[2])
	}
	for i, l := range lists {
		for _, j := range l {
			if int(j) == i {
				t.Errorf("город %d в собственном списке соседей", i)
			}
		}
	}
}

func TestNearestNeighborHandCase(t *testing.T) {
	// Прямоугольник 4×3: NN из города 0 идёт 0→3(3)→2(4)→1(5): длина 16,
	// хотя оптимум — периметр 14. NN жаден и это честно показывает.
	m := [][]float64{
		{0, 4, 5, 3},
		{4, 0, 3, 5},
		{5, 3, 0, 4},
		{3, 5, 4, 0},
	}
	got := NearestNeighbor(m)
	want := []int32{0, 3, 2, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("NN = %v, хочу %v", got, want)
		}
	}
}

// twoOptHasImprovingMove — полный O(n²) скан 2-opt-окрестности.
func twoOptHasImprovingMove(tr *tour.Tour, m [][]float64) bool {
	n := tr.Len()
	o := tr.Order()
	for i := 0; i < n-1; i++ {
		for j := i + 1; j < n; j++ {
			a, b := o[i], o[(i+1)%n]
			c, d := o[j], o[(j+1)%n]
			if b == c || a == d {
				continue
			}
			if m[a][c]+m[b][d]-m[a][b]-m[c][d] < -1e-9 {
				return true
			}
		}
	}
	return false
}

// orOptHasImprovingMove — полный скан Or-opt-окрестности (сегменты 1–3).
func orOptHasImprovingMove(tr *tour.Tour, m [][]float64) bool {
	n := tr.Len()
	o := tr.Order()
	for segLen := 1; segLen <= 3; segLen++ {
		if n-segLen < 2 {
			continue
		}
		for start := 0; start < n; start++ {
			first, last := o[start], o[(start+segLen-1)%n]
			p, s := o[(start-1+n)%n], o[(start+segLen)%n]
			cur := m[p][first] + m[last][s] - m[p][s]
			for k := 0; k < n; k++ {
				u, v := o[k], o[(k+1)%n]
				uInSeg := (k-start+n)%n < segLen
				vInSeg := (k+1-start+n)%n < segLen
				if uInSeg || vInSeg {
					continue
				}
				if u == p && v == s {
					continue
				}
				if m[u][first]+m[last][v]-m[u][v]-cur < -1e-9 {
					return true
				}
			}
		}
	}
	return false
}

// Property (§11 M2+): LocalSearch улучшает старт и сходится в локальный
// оптимум — после него нет ни одного улучшающего хода обеих окрестностей.
func TestLocalSearchConverges(t *testing.T) {
	const n = 30
	r := rng.New(2)
	m := randomSymMatrix(r, n)
	for trial := 0; trial < 10; trial++ {
		tr, err := tour.New(r.Permutation(n), m)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		initial := tr.Length()
		final, moves := LocalSearch(tr, m, DefaultConfig(), nil)
		if final > initial+1e-9 {
			t.Fatalf("trial %d: локальный поиск ухудшил тур: %v → %v", trial, initial, final)
		}
		if moves == 0 && final < initial-1e-9 {
			t.Fatalf("trial %d: длина изменилась без ходов", trial)
		}
		if twoOptHasImprovingMove(tr, m) {
			t.Fatalf("trial %d: после LocalSearch остался улучшающий 2-opt ход", trial)
		}
		if orOptHasImprovingMove(tr, m) {
			t.Fatalf("trial %d: после LocalSearch остался улучшающий Or-opt ход", trial)
		}
		if _, err := tour.New(tr.Order(), m); err != nil {
			t.Fatalf("trial %d: итог не перестановка: %v", trial, err)
		}
	}
}

// DoD M2: eil51 из случайного старта — gap ≤ 8% (plan.md §10.2, §5.6).
func TestEil51RandomStartGap(t *testing.T) {
	in, err := tsplib.Load("../../data/eil51.tsp")
	if err != nil {
		t.Fatalf("eil51: %v", err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	const opt = 426.0
	for seed := int64(1); seed <= 5; seed++ {
		tr, err := tour.New(rng.New(seed).Permutation(51), m)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		length, _ := LocalSearch(tr, m, DefaultConfig(), nil)
		gap := (length - opt) / opt * 100
		if gap > 8 {
			t.Errorf("seed %d: gap = %.2f%% > 8%%", seed, gap)
		}
		t.Logf("seed %d: длина %.0f, gap %.2f%%", seed, length, gap)
	}
}

// DoD M2: pcb442 конвергирует за секунды (plan.md §10.2).
func TestPcb442ConvergesQuickly(t *testing.T) {
	in, err := tsplib.Load("../../data/pcb442.tsp")
	if err != nil {
		t.Fatalf("pcb442: %v", err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	tr, err := tour.New(rng.New(1).Permutation(442), m)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	start := time.Now()
	length, moves := LocalSearch(tr, m, DefaultConfig(), nil)
	elapsed := time.Since(start)
	if elapsed > 10*time.Second {
		t.Errorf("pcb442 конвергировал за %v — слишком медленно", elapsed)
	}
	gap := (length - 50778) / 50778 * 100
	if gap > 15 {
		t.Errorf("pcb442: gap = %.2f%% — слишком плохо для 2-opt+Or-opt", gap)
	}
	t.Logf("pcb442: длина %.0f, gap %.2f%%, ходов %d, за %v", length, gap, moves, elapsed)
}

func TestLocalSearchDeterminism(t *testing.T) {
	in, err := tsplib.Load("../../data/eil51.tsp")
	if err != nil {
		t.Fatalf("eil51: %v", err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	tr1, _ := tour.New(rng.New(42).Permutation(51), m)
	tr2, _ := tour.New(rng.New(42).Permutation(51), m)
	l1, m1 := LocalSearch(tr1, m, DefaultConfig(), nil)
	l2, m2 := LocalSearch(tr2, m, DefaultConfig(), nil)
	if !closeEnough(l1, l2) || m1 != m2 {
		t.Fatalf("одинаковые seed дали разные результаты: %v/%d и %v/%d", l1, m1, l2, m2)
	}
	for i := range tr1.Order() {
		if tr1.Order()[i] != tr2.Order()[i] {
			t.Fatalf("туры разошлись на позиции %d", i)
		}
	}
}

// Режимы ускорений для E2/E5 (план §8.3): none не трогает входной тур;
// наивный 2-opt сходится (без улучшающих ходов) не хуже старта; полный
// LS не хуже наивного.
func TestAccelModes(t *testing.T) {
	in, err := tsplib.Load("../../data/eil51.tsp")
	if err != nil {
		t.Fatalf("eil51: %v", err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	perm := rng.New(9).Permutation(51)

	// none: только построение — длина входного тура, ходов нет.
	tr0, _ := tour.New(append([]int32(nil), perm...), m)
	input := tr0.Length()
	l0, moves0 := LocalSearch(tr0, m, Config{}, nil)
	if !closeEnough(l0, input) || moves0 != 0 {
		t.Fatalf("none: длина изменилась (%v → %v) или были ходы (%d)", input, l0, moves0)
	}

	// naive: 2-opt без ускорений — сходится, не хуже старта.
	permCopy := append([]int32(nil), perm...)
	tr1, _ := tour.New(permCopy, m)
	l1, _ := LocalSearch(tr1, m, Config{UseTwoOpt: true}, nil)
	if l1 > input+1e-9 {
		t.Fatalf("naive ухудшил тур: %v → %v", input, l1)
	}
	if twoOptHasImprovingMove(tr1, m) {
		t.Fatal("naive не сошёлся: остался улучшающий 2-opt ход")
	}

	// full: полный LS сходится (не хуже старта). Качество по-поэпизодно
	// может отличаться от наивного в любую сторону — другой порядок первых
	// улучшений даёт другой локальный оптимум; E2/E3 сравнивают в среднем.
	tr2, _ := tour.New(append([]int32(nil), perm...), m)
	l2, _ := LocalSearch(tr2, m, DefaultConfig(), nil)
	if l2 > input+1e-9 {
		t.Fatalf("full ухудшил тур: %v → %v", input, l2)
	}
	if twoOptHasImprovingMove(tr2, m) || orOptHasImprovingMove(tr2, m) {
		t.Fatal("full не сошёлся: остался улучшающий ход")
	}
}
