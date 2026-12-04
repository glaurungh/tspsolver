// Package rng — детерминированный ГПСЧ xorshift64. Вся случайность алгоритмов
// идёт только через него: один и тот же seed обязан давать одну и ту же
// последовательность (AGENTS.md §6).
package rng

// goldenRatio — ненулевое состояние по умолчанию для seed = 0
// (xorshift не работает с нулевым состоянием).
const goldenRatio uint64 = 0x9E3779B97F4A7C15

// RNG — генератор xorshift64 (Марсалья, 2003).
type RNG struct {
	state uint64
}

// New создаёт генератор, засеянный значением seed.
func New(seed int64) *RNG {
	s := uint64(seed)
	if s == 0 {
		s = goldenRatio
	}
	return &RNG{state: s}
}

// Next возвращает следующее 64-битное случайное число.
func (r *RNG) Next() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

// Float64 возвращает случайное число из полуинтервала [0, 1).
func (r *RNG) Float64() float64 {
	return float64(r.Next()>>11) / float64(1<<53)
}

// Permutation возвращает случайную перестановку 0..n-1 (Fisher–Yates).
func (r *RNG) Permutation(n int) []int32 {
	p := make([]int32, n)
	for i := range p {
		p[i] = int32(i)
	}
	for i := n - 1; i > 0; i-- {
		j := int(r.Next() % uint64(i+1))
		p[i], p[j] = p[j], p[i]
	}
	return p
}
