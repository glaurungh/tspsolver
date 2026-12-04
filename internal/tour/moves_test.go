package tour

import (
	"testing"

	"github.com/glaurungh/tspsolver/internal/rng"
)

// checkInvariants проверяет все инварианты тура: order — перестановка,
// pos синхронен с order, кэш длины совпадает с пересчётом по матрице.
func checkInvariants(t *testing.T, tr *Tour, m [][]float64) {
	t.Helper()
	if !isPermutation(tr.order) {
		t.Fatalf("order не перестановка: %v", tr.order)
	}
	for city, p := range tr.pos {
		if tr.order[p] != int32(city) {
			t.Fatalf("pos рассинхронен: pos[%d]=%d, order[%d]=%d", city, p, p, tr.order[p])
		}
	}
	want := Length(tr.order, m)
	if !closeEnough(want, tr.length) {
		t.Fatalf("кэш длины %v не совпал с пересчётом %v", tr.length, want)
	}
}

func TestApplyTwoOptHandCase(t *testing.T) {
	m4 := [][]float64{
		{0, 1, 2, 1},
		{1, 0, 1, 2},
		{2, 1, 0, 1},
		{1, 2, 1, 0},
	}
	tr, err := New([]int32{0, 1, 2, 3}, m4)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Разворот отрезка [1..2]: [0,1,2,3] → [0,2,1,3].
	a, b, c, d := 0, 1, 2, 3
	delta := m4[a][c] + m4[b][d] - m4[a][b] - m4[c][d] // 2+2-1-1 = 2
	tr.ApplyTwoOpt(0, 2, delta)
	want := []int32{0, 2, 1, 3}
	for i, v := range want {
		if tr.order[i] != v {
			t.Fatalf("order = %v, хочу %v", tr.order, want)
		}
	}
	if tr.pos[1] != 2 || tr.pos[2] != 1 {
		t.Errorf("pos после хода: pos[1]=%d pos[2]=%d", tr.pos[1], tr.pos[2])
	}
	checkInvariants(t, tr, m4)
}

func TestApplyOrOptHandCase(t *testing.T) {
	m5 := make([][]float64, 5)
	for i := range m5 {
		m5[i] = make([]float64, 5)
	}
	tr, err := New([]int32{0, 1, 2, 3, 4}, m5)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Нулевая матрица: любая дельта 0; проверяем только перестроение порядка.
	// Перенос отрезка [1,2] (start=1, segLen=2) после города 4 (insertIdx=4):
	// [0,1,2,3,4] → [0,3,4,1,2].
	tr.ApplyOrOpt(1, 2, 4, 0)
	want := []int32{0, 3, 4, 1, 2}
	for i, v := range want {
		if tr.order[i] != v {
			t.Fatalf("order = %v, хочу %v", tr.order, want)
		}
	}
	checkInvariants(t, tr, m5)
}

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

// Property (§11 M2+): после КАЖДОГО хода (в том числе неулучшающего и
// ухудшащего) тур остаётся перестановкой, pos синхронен, кэш длины верен.
func TestMovesKeepInvariants(t *testing.T) {
	const n = 40
	r := rng.New(11)
	m := randomSymMatrix(r, n)
	for trial := 0; trial < 30; trial++ {
		tr, err := New(r.Permutation(n), m)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		for step := 0; step < 50; step++ {
			o := tr.order
			switch r.Next() % 2 {
			case 0: // случайный 2-opt
				i := int(r.Next() % uint64(n))
				j := int(r.Next() % uint64(n))
				if i == j {
					continue
				}
				if i > j {
					i, j = j, i
				}
				a, b := o[i], o[(i+1)%n]
				c, d := o[j], o[(j+1)%n]
				if b == c || a == d {
					continue
				}
				delta := m[a][c] + m[b][d] - m[a][b] - m[c][d]
				tr.ApplyTwoOpt(i, j, delta)
			case 1: // случайный Or-opt
				start := int(r.Next() % uint64(n))
				segLen := 1 + int(r.Next()%3)
				ins := int(r.Next() % uint64(n))
				// Тот же фильтр, что в OrOptPass: u и v не внутри отрезка.
				if (ins-start+n)%n < segLen || (ins+1-start+n)%n < segLen {
					continue
				}
				first, last := o[start], o[(start+segLen-1)%n]
				p, s := o[(start-1+n)%n], o[(start+segLen)%n]
				u, v := o[ins], o[(ins+1)%n]
				if u == p && v == s {
					continue
				}
				cur := m[p][first] + m[last][s] - m[p][s]
				delta := m[u][first] + m[last][v] - m[u][v] - cur
				tr.ApplyOrOpt(start, segLen, ins, delta)
			}
			checkInvariants(t, tr, m)
		}
	}
}
