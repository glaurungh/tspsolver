package rng

import (
	"reflect"
	"testing"
)

func sequence(r *RNG, n int) []uint64 {
	out := make([]uint64, n)
	for i := range out {
		out[i] = r.Next()
	}
	return out
}

// Правило 3 (детерминизм): один и тот же seed обязан давать одну и ту же
// последовательность.
func TestDeterminismSameSeed(t *testing.T) {
	a := sequence(New(42), 100)
	b := sequence(New(42), 100)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("одинаковые seed дали разные последовательности")
	}
}

func TestSeedZeroDeterministic(t *testing.T) {
	a := sequence(New(0), 32)
	b := sequence(New(0), 32)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("seed 0 не детерминирован")
	}
}

// xorshift — биекция на ненулевых состояниях: разные состояния дают разные
// первые значения (состояния New(1) и New(2) различны).
func TestDifferentSeedsDiffer(t *testing.T) {
	if New(1).Next() == New(2).Next() {
		t.Fatal("разные seed дали одинаковый первый выход")
	}
}

func TestFloat64InRange(t *testing.T) {
	r := New(7)
	for i := 0; i < 1000; i++ {
		v := r.Float64()
		if v < 0 || v >= 1 {
			t.Fatalf("Float64() = %v вне [0,1)", v)
		}
	}
}
