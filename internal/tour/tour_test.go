package tour

import (
	"math"
	"testing"

	"github.com/glaurungh/tspsolver/internal/rng"
)

func closeEnough(a, b float64) bool { return math.Abs(a-b) <= 1e-6 }

// Три города: d(0,1)=5, d(1,2)=4, d(0,2)=7 → тур 0-1-2-0 имеет длину 16.
var handMatrix = [][]float64{
	{0, 5, 7},
	{5, 0, 4},
	{7, 4, 0},
}

func TestLengthHandCase(t *testing.T) {
	got := Length([]int32{0, 1, 2}, handMatrix)
	if !closeEnough(got, 16) {
		t.Errorf("Length([0,1,2]) = %v, хочу 16", got)
	}
}

func TestNewAndLength(t *testing.T) {
	tr, err := New([]int32{0, 1, 2}, handMatrix)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !closeEnough(tr.Length(), 16) {
		t.Errorf("Length() = %v, хочу 16", tr.Length())
	}
	if got := tr.Order(); len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Errorf("Order() = %v, хочу [0 1 2]", got)
	}
}

func TestNewCopiesInput(t *testing.T) {
	order := []int32{0, 1, 2}
	tr, err := New(order, handMatrix)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	order[0] = 1 // портим внешний срез
	if tr.Order()[0] != 0 {
		t.Error("New не скопировал вход: внешний срез влияет на тур")
	}
}

func TestNewErrors(t *testing.T) {
	cases := []struct {
		name  string
		order []int32
		m     [][]float64
	}{
		{"дубль города", []int32{0, 0, 1}, handMatrix},
		{"вне диапазона", []int32{0, 1, 3}, handMatrix},
		{"отрицательный", []int32{0, -1, 2}, handMatrix},
		{"размер не тот", []int32{0, 1}, handMatrix},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := New(c.order, c.m); err == nil {
				t.Fatalf("ожидалась ошибка, её нет")
			}
		})
	}
}

// Property (AGENTS.md §11 M2+): длина тура инвариантна к циклической ротации
// и к реверсу — это одна и та же замкнутая последовательность рёбер.
func TestRotationReversalInvariant(t *testing.T) {
	const n = 7
	r := rng.New(1)
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := float64(1 + r.Next()%100)
			m[i][j], m[j][i] = d, d
		}
	}
	for trial := 0; trial < 50; trial++ {
		perm := make([]int32, n)
		for i := range perm {
			perm[i] = int32(i)
		}
		for i := n - 1; i > 0; i-- { // Fisher–Yates
			j := int(r.Next() % uint64(i+1))
			perm[i], perm[j] = perm[j], perm[i]
		}
		base := Length(perm, m)
		for k := 1; k < n; k++ {
			rot := append(append([]int32(nil), perm[k:]...), perm[:k]...)
			if got := Length(rot, m); !closeEnough(got, base) {
				t.Fatalf("trial %d: ротация на %d изменила длину: %v против %v", trial, k, got, base)
			}
		}
		rev := make([]int32, n)
		for i := range perm {
			rev[i] = perm[n-1-i]
		}
		if got := Length(rev, m); !closeEnough(got, base) {
			t.Fatalf("trial %d: реверс изменил длину: %v против %v", trial, got, base)
		}
	}
}
