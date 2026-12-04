package ga

import (
	"math"
	"testing"
	"time"

	"github.com/glaurungh/tspsolver/internal/geom"
	"github.com/glaurungh/tspsolver/internal/rng"
	"github.com/glaurungh/tspsolver/internal/tsplib"
)

func closeEnough(a, b float64) bool { return math.Abs(a-b) <= 1e-6 }

func isPerm(s []int32) bool {
	seen := make([]bool, len(s))
	for _, v := range s {
		if v < 0 || int(v) >= len(s) || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}

// Эталонный пример OX из plan.md §6.2 — побитово ожидаемый потомок.
// Пример плана использует города 1..8; здесь он переведён в 0-based
// нумерацию проекта (города 0..7), семантика примера не меняется:
// отрезок позиций 2–4 копируется, остальные — по порядку второго родителя.
func TestOrderCrossoverPlanExample(t *testing.T) {
	a := []int32{1, 3, 6, 0, 4, 7, 2, 5} // план: [2,4,7,1,5,8,3,6] − 1
	b := []int32{6, 4, 1, 5, 7, 3, 0, 2} // план: [7,5,2,6,8,4,1,3] − 1
	got := OrderCrossoverAt(a, b, 2, 4)
	want := []int32{3, 2, 6, 0, 4, 1, 5, 7} // план: [4,3,7,1,5,2,6,8] − 1
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("OX = %v, хочу %v (пример plan.md §6.2)", got, want)
		}
	}
}

func TestOrderCrossoverKeepsPermutation(t *testing.T) {
	r := rng.New(1)
	for trial := 0; trial < 200; trial++ {
		a := r.Permutation(13)
		b := r.Permutation(13)
		child := OrderCrossover(a, b, r)
		if !isPerm(child) {
			t.Fatalf("trial %d: OX сломал перестановку: %v", trial, child)
		}
	}
}

func TestInvertAtHandCase(t *testing.T) {
	o := []int32{0, 1, 2, 3, 4}
	if !InvertAt(o, 1, 3) {
		t.Fatal("InvertAt не сработал")
	}
	want := []int32{0, 3, 2, 1, 4}
	for i := range want {
		if o[i] != want[i] {
			t.Fatalf("после инверсии %v, хочу %v", o, want)
		}
	}
	if InvertAt(o, 3, 1) {
		t.Fatal("i > j не должен ничего делать")
	}
}

func TestMutate(t *testing.T) {
	r := rng.New(2)
	// p=0: мутаций нет.
	for trial := 0; trial < 50; trial++ {
		o := r.Permutation(10)
		if Mutate(o, 0, r) {
			t.Fatal("p=0, но мутация случилась")
		}
	}
	// p=1: перестановка сохраняется.
	for trial := 0; trial < 50; trial++ {
		o := r.Permutation(10)
		Mutate(o, 1, r)
		if !isPerm(o) {
			t.Fatalf("trial %d: мутация сломала перестановку: %v", trial, o)
		}
	}
}

func TestTournamentDeterministic(t *testing.T) {
	lens := []float64{10, 5, 7, 5, 9}
	for trial := 0; trial < 50; trial++ {
		k := 1 + trial%5
		got := Tournament(lens, k, rng.New(int64(trial)))
		if got < 0 || got >= len(lens) {
			t.Fatalf("trial %d: индекс вне диапазона: %d", trial, got)
		}
		// Независимый пересчёт ожидаемого победителя по тем же вытяжкам ГПСЧ
		// (выборка с возвращением, тай-брейк — меньший индекс).
		r2 := rng.New(int64(trial))
		want := int(r2.Next() % uint64(len(lens)))
		for i := 1; i < k; i++ {
			c := int(r2.Next() % uint64(len(lens)))
			if lens[c] < lens[want] || (lens[c] == lens[want] && c < want) {
				want = c
			}
		}
		if got != want {
			t.Fatalf("trial %d: tournament = %d, ожидалось %d", trial, got, want)
		}
	}
}

func TestDiversityValues(t *testing.T) {
	ident := [][]int32{{0, 1, 2, 3}, {0, 1, 2, 3}, {0, 1, 2, 3}}
	if d := Diversity(ident); d != 0 {
		t.Errorf("одинаковые особи: diversity = %v, хочу 0", d)
	}
	opposite := [][]int32{{0, 1, 2, 3}, {3, 2, 1, 0}}
	if d := Diversity(opposite); !closeEnough(d, 1) {
		t.Errorf("максимально разные: diversity = %v, хочу 1", d)
	}
}

func TestRunRequiresBudget(t *testing.T) {
	m := [][]float64{{0, 1}, {1, 0}}
	if _, _, _, _, err := Run(m, rng.New(1), Config{}, 0, nil); err == nil {
		t.Fatal("ожидалась ошибка при нулевом бюджете")
	}
}

// Чистый ГА на eil51: валидный результат, живая эволюция, разнообразие
// в прогрессе в допустимом диапазоне.
func TestRunEil51(t *testing.T) {
	in, err := tsplib.Load("../../data/eil51.tsp")
	if err != nil {
		t.Fatalf("eil51: %v", err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	var lastDiv float64
	order, best, gens, evals, err := Run(m, rng.New(42), Config{}, 1500*time.Millisecond,
		func(gen int64, best float64, div float64) {
			if div < 0 || div > 1 {
				t.Errorf("diversity = %v вне [0,1]", div)
			}
			lastDiv = div
		})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !isPerm(order) {
		t.Fatalf("best не перестановка")
	}
	if gens == 0 || evals == 0 {
		t.Fatalf("эволюция не шла: gens=%d evals=%d", gens, evals)
	}
	if best <= 0 || lastDiv == 0 {
		t.Errorf("best=%v lastDiv=%v", best, lastDiv)
	}
	t.Logf("eil51 чистый ГА: best %.0f, gap %.2f%%, поколений %d, evals %d, diversity %.3f",
		best, (best-426)/426*100, gens, evals, lastDiv)
}

// Схема steady-state тоже работает и валидна.
func TestRunSteadyState(t *testing.T) {
	in, err := tsplib.Load("../../data/eil51.tsp")
	if err != nil {
		t.Fatalf("eil51: %v", err)
	}
	m, err := geom.Matrix(in.Coords, in.EdgeWeightType)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	cfg := Config{SteadyState: true}
	order, best, gens, _, err := Run(m, rng.New(5), cfg, 800*time.Millisecond, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !isPerm(order) || gens == 0 || best <= 0 {
		t.Fatalf("steady-state: order/gens/best не валидны")
	}
}
