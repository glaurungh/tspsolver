// Package ga — чистый генетический алгоритм на перестановках городов
// (plan.md §6): турнирный отбор, OX-кроссовер, мутация-инверсия, элитизм,
// схемы замены generational/steady-state, мониторинг разнообразия.
package ga

import (
	"github.com/glaurungh/tspsolver/internal/rng"
)

// OrderCrossoverAt — OX (order crossover) с заданными сечениями [lo..hi]
// (план §6.2): отрезок первого родителя копируется на те же места, остальные
// города досыпаются в порядке второго родителя (читая b с позиции lo по
// кругу) в пустые позиции начиная сразу после отрезка.
// Города в перестановках нумеруются 0..n-1.
func OrderCrossoverAt(a, b []int32, lo, hi int) []int32 {
	n := len(a)
	child := make([]int32, n)
	inSeg := make([]bool, n)
	for i := lo; i <= hi; i++ {
		child[i] = a[i]
		inSeg[a[i]] = true
	}
	w := (hi + 1) % n
	for k := 0; k < n; k++ {
		c := b[(lo+k)%n]
		if inSeg[c] {
			continue
		}
		child[w] = c
		w = (w + 1) % n
	}
	return child
}

// OrderCrossover — OX со случайным сечением: lo ∈ [0, n-1], hi ∈ [lo, n-1].
func OrderCrossover(a, b []int32, r *rng.RNG) []int32 {
	n := len(a)
	lo := int(r.Next() % uint64(n))
	hi := lo + int(r.Next()%uint64(n-lo))
	return OrderCrossoverAt(a, b, lo, hi)
}
