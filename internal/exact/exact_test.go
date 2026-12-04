package exact

import (
	"math"
	"os"
	"testing"

	"github.com/glaurungh/tspsolver/internal/rng"
)

func closeEnough(a, b float64) bool { return math.Abs(a-b) <= 1e-6 }

// Прямоугольник 4×3: периметр 14 оптимален; тур через диагональ стоит 16.
var rectMatrix = [][]float64{
	{0, 4, 5, 3},
	{4, 0, 3, 5},
	{5, 3, 0, 4},
	{3, 5, 4, 0},
}

func TestBruteforceHandCase(t *testing.T) {
	order, best, _, err := Bruteforce(rectMatrix, nil)
	if err != nil {
		t.Fatalf("Bruteforce: %v", err)
	}
	if !closeEnough(best, 14) {
		t.Fatalf("best = %v, хочу 14", best)
	}
	// Оптимум — периметр; направления эквивалентны: 0-1-2-3 или 0-3-2-1.
	if !(order[0] == 0 && ((order[1] == 1 && order[2] == 2 && order[3] == 3) ||
		(order[1] == 3 && order[2] == 2 && order[3] == 1))) {
		t.Errorf("order = %v, хочу периметр 0-1-2-3 или 0-3-2-1", order)
	}
}

func TestHeldKarpHandCase(t *testing.T) {
	order, best, iters, err := HeldKarp(rectMatrix, nil)
	if err != nil {
		t.Fatalf("HeldKarp: %v", err)
	}
	if !closeEnough(best, 14) {
		t.Fatalf("best = %v, хочу 14", best)
	}
	if order[0] != 0 || len(order) != 4 {
		t.Fatalf("order = %v, старт должен быть 0", order)
	}
	if iters < 1 {
		t.Errorf("iters = %d, ожидались обработанные состояния", iters)
	}
}

func TestHeldKarpMatchesBruteforce(t *testing.T) {
	m := randomMatrix(rng.New(3), 9)
	hOrder, hBest, _, err := HeldKarp(m, nil)
	if err != nil {
		t.Fatalf("HeldKarp: %v", err)
	}
	_, bBest, _, err := Bruteforce(m, nil)
	if err != nil {
		t.Fatalf("Bruteforce: %v", err)
	}
	if !closeEnough(hBest, bBest) {
		t.Fatalf("длины разошлись: HK %v, BF %v", hBest, bBest)
	}
	if !closeEnough(tourLength(hOrder, m), hBest) {
		t.Fatalf("HK: кэш длины %v не совпал с пересчётом %v", hBest, tourLength(hOrder, m))
	}
}

func tourLength(order []int32, m [][]float64) float64 {
	total := 0.0
	for i := 0; i < len(order); i++ {
		total += m[order[i]][order[(i+1)%len(order)]]
	}
	return total
}

// randomMatrix — случайная симметричная матрица с нулевой диагональю.
func randomMatrix(r *rng.RNG, n int) [][]float64 {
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

// Быстрая часть кросс-теста (всегда): малые n — сдержанная доля §11.
func TestCrossExactBruteforceFast(t *testing.T) {
	cross(t, 8, 10, 20)
}

// Полный кросс-тест M1 (AGENTS.md §11): 200 случайных инстансов n = 8–12.
// Медленный из-за перебора на n = 12: TSP_SLOW=1 go test ./...
func TestCrossExactBruteforceSlow(t *testing.T) {
	if os.Getenv("TSP_SLOW") == "" {
		t.Skip("медленный кросс-тест: запускается с TSP_SLOW=1")
	}
	cross(t, 8, 12, 40)
}

// cross проверяет: длина Held–Karp == длина Bruteforce на случайных матрицах
// n = lo..hi, seedsPerN инстансов на каждое n (допуск 1e-6).
func cross(t *testing.T, lo, hi, seedsPerN int) {
	t.Helper()
	for n := lo; n <= hi; n++ {
		for s := 0; s < seedsPerN; s++ {
			m := randomMatrix(rng.New(int64(n*1000+s)), n)
			_, hBest, _, err := HeldKarp(m, nil)
			if err != nil {
				t.Fatalf("n=%d seed=%d: HeldKarp: %v", n, s, err)
			}
			_, bBest, _, err := Bruteforce(m, nil)
			if err != nil {
				t.Fatalf("n=%d seed=%d: Bruteforce: %v", n, s, err)
			}
			if !closeEnough(hBest, bBest) {
				t.Fatalf("n=%d seed=%d: HK %v != BF %v", n, s, hBest, bBest)
			}
		}
	}
}

func TestHeldKarpProgressCallback(t *testing.T) {
	m := randomMatrix(rng.New(5), 14)
	var calls int64
	_, best, iters, err := HeldKarp(m, func(done int64) { calls++ })
	if err != nil {
		t.Fatalf("HeldKarp: %v", err)
	}
	if calls == 0 || iters < 1 {
		t.Errorf("progress не вызывался: calls=%d iters=%d", calls, iters)
	}
	if best <= 0 {
		t.Errorf("best = %v", best)
	}
}

func TestSizeLimits(t *testing.T) {
	if _, _, _, err := HeldKarp(make([][]float64, 25), nil); err == nil {
		t.Error("HeldKarp(25): ожидалась ошибка потолка памяти")
	}
	if _, _, _, err := HeldKarp(nil, nil); err == nil {
		t.Error("HeldKarp(пустая): ожидалась ошибка")
	}
	if _, _, _, err := Bruteforce(make([][]float64, 13), nil); err == nil {
		t.Error("Bruteforce(13): ожидалась ошибка")
	}
}
