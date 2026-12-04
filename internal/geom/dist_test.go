package geom

import (
	"math"
	"testing"

	"github.com/glaurungh/tspsolver/internal/tour"
	"github.com/glaurungh/tspsolver/internal/tsplib"
)

func closeEnough(a, b float64) bool { return math.Abs(a-b) <= 1e-6 }

func TestDistEUC2DHandPairs(t *testing.T) {
	// Ручной подсчёт (обязательный тест M0): round(sqrt(dx²+dy²)).
	cases := []struct{ x1, y1, x2, y2, want float64 }{
		{0, 0, 3, 4, 5}, // ровно 5
		{0, 0, 1, 1, 1}, // sqrt(2) ≈ 1.414 → 1
		{0, 0, 1, 2, 2}, // sqrt(5) ≈ 2.236 → 2
		{0, 0, 2, 5, 5}, // sqrt(29) ≈ 5.385 → 5
		{3, 4, 0, 0, 5}, // симметрия
	}
	for _, c := range cases {
		got, err := Dist(c.x1, c.y1, c.x2, c.y2, tsplib.EUC2D)
		if err != nil {
			t.Fatalf("Dist: %v", err)
		}
		if !closeEnough(got, c.want) {
			t.Errorf("EUC_2D((%v,%v)-(%v,%v)) = %v, хочу %v", c.x1, c.y1, c.x2, c.y2, got, c.want)
		}
	}
}

func TestDistCEIL2D(t *testing.T) {
	cases := []struct{ x1, y1, x2, y2, want float64 }{
		{0, 0, 1, 1, 2}, // sqrt(2) ≈ 1.414 → 2 (round дал бы 1 — тест различает округления)
		{0, 0, 3, 4, 5},
		{0, 0, 2, 3, 4}, // sqrt(13) ≈ 3.606 → 4
	}
	for _, c := range cases {
		got, err := Dist(c.x1, c.y1, c.x2, c.y2, tsplib.CEIL2D)
		if err != nil {
			t.Fatalf("Dist: %v", err)
		}
		if !closeEnough(got, c.want) {
			t.Errorf("CEIL_2D((%v,%v)-(%v,%v)) = %v, хочу %v", c.x1, c.y1, c.x2, c.y2, got, c.want)
		}
	}
}

func TestDistATT(t *testing.T) {
	cases := []struct{ x1, y1, x2, y2, want float64 }{
		{0, 0, 3, 3, 2}, // sqrt(18/10) ≈ 1.342 → 2
		{0, 0, 1, 0, 1}, // sqrt(1/10) ≈ 0.316 → 1
	}
	for _, c := range cases {
		got, err := Dist(c.x1, c.y1, c.x2, c.y2, tsplib.ATT)
		if err != nil {
			t.Fatalf("Dist: %v", err)
		}
		if !closeEnough(got, c.want) {
			t.Errorf("ATT((%v,%v)-(%v,%v)) = %v, хочу %v", c.x1, c.y1, c.x2, c.y2, got, c.want)
		}
	}
}

func TestDistUnknownType(t *testing.T) {
	if _, err := Dist(0, 0, 1, 1, "GEO"); err == nil {
		t.Error("ожидалась ошибка для неизвестного EDGE_WEIGHT_TYPE")
	}
}

func TestMatrixSymmetric(t *testing.T) {
	coords := []tsplib.Point{{X: 0, Y: 0}, {X: 3, Y: 4}, {X: 0, Y: 7}, {X: 1, Y: 1}}
	m, err := Matrix(coords, tsplib.EUC2D)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	for i := range m {
		if m[i][i] != 0 {
			t.Errorf("m[%d][%d] = %v, хочу 0", i, i, m[i][i])
		}
		for j := i + 1; j < len(m); j++ {
			if m[i][j] != m[j][i] {
				t.Errorf("матрица не симметрична: m[%d][%d]=%v, m[%d][%d]=%v", i, j, m[i][j], j, i, m[j][i])
			}
		}
	}
	if !closeEnough(m[0][1], 5) || !closeEnough(m[0][2], 7) || !closeEnough(m[1][2], 4) {
		t.Errorf("расстояния неверны: m[0][1]=%v m[0][2]=%v m[1][2]=%v", m[0][1], m[0][2], m[1][2])
	}
	if _, err := Matrix(coords, "GEO"); err == nil {
		t.Error("ожидалась ошибка для неизвестного EDGE_WEIGHT_TYPE")
	}
}

// berlin52Optimal — оптимальный тур berlin52 (0-based), найденный локально
// 2-opt+Or-opt и самовалидированный: его длина с EUC_2D ровно 7542.
var berlin52Optimal = []int32{
	21, 0, 48, 31, 44, 18, 40, 7, 8, 9, 42, 32, 50, 10, 51, 13, 12, 46, 25, 26,
	27, 11, 24, 3, 5, 14, 4, 23, 47, 37, 36, 39, 38, 35, 34, 33, 43, 45, 15, 28,
	49, 19, 22, 29, 1, 6, 41, 20, 16, 2, 17, 30,
}

// Главный тест округления M0 (DoD вехи): berlin52 даёт оптимум 7542 только при
// округлении round (EUC_2D); при ceil длина другая. Съехало на ±1 — формула не та.
func TestBerlin52Optimal7542(t *testing.T) {
	in, err := tsplib.Load("../../data/berlin52.tsp")
	if err != nil {
		t.Fatalf("не удалось открыть data/berlin52.tsp: %v", err)
	}
	if in.Dimension != 52 {
		t.Fatalf("DIMENSION = %d, хочу 52 — файл данных повреждён", in.Dimension)
	}
	m, err := Matrix(in.Coords, tsplib.EUC2D)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	got := tour.Length(berlin52Optimal, m)
	if !closeEnough(got, 7542) {
		t.Fatalf("длина оптимального тура berlin52 = %v, хочу 7542 (округление не то?)", got)
	}
	mc, err := Matrix(in.Coords, tsplib.CEIL2D)
	if err != nil {
		t.Fatalf("Matrix CEIL_2D: %v", err)
	}
	if closeEnough(tour.Length(berlin52Optimal, mc), 7542) {
		t.Fatal("негативный контроль: CEIL_2D тоже дал 7542 — тест не различает округления")
	}
}
