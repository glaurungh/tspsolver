package ga

import (
	"github.com/glaurungh/tspsolver/internal/rng"
)

// InvertAt разворачивает отрезок order[i..j] (i ≤ j) на месте — инверсия
// согласована с геометрией 2-opt и портит вдвое меньше рёбер, чем обмен
// двух городов (план §6.2). Возвращает true, если отрезок развернулся.
func InvertAt(order []int32, i, j int) bool {
	if i < 0 || j >= len(order) || i >= j {
		return false
	}
	for k, l := i, j; k < l; k, l = k+1, l-1 {
		order[k], order[l] = order[l], order[k]
	}
	return true
}

// Mutate инвертирует случайный отрезок с вероятностью p (на особь).
// Возвращает true, если мутация случилась.
func Mutate(order []int32, p float64, r *rng.RNG) bool {
	if r.Float64() >= p {
		return false
	}
	n := len(order)
	i := int(r.Next() % uint64(n))
	j := i + int(r.Next()%uint64(n-i))
	return InvertAt(order, i, j)
}
