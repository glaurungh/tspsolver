// Package tour представляет замкнутый маршрут и его длину по готовой матрице
// расстояний. Инвариант пакета: order — всегда корректная перестановка
// 0..n-1 (защищается тестами, AGENTS.md §4 правило 4).
package tour

import (
	"fmt"
)

// Tour — тур: order — перестановка городов, length — кэш длины по матрице.
type Tour struct {
	order  []int32
	length float64
}

// New строит тур из перестановки order поверх матрицы m и проверяет
// инвариант: |order| == len(m) и order — перестановка 0..n-1.
func New(order []int32, m [][]float64) (*Tour, error) {
	if len(order) != len(m) {
		return nil, fmt.Errorf("tour: длина тура %d не совпадает с матрицей %d×%d",
			len(order), len(m), len(m))
	}
	if !isPermutation(order) {
		return nil, fmt.Errorf("tour: order не является перестановкой 0..%d", len(order)-1)
	}
	o := append([]int32(nil), order...)
	return &Tour{order: o, length: Length(o, m)}, nil
}

// Length считает длину замкнутого тура по матрице m: рёбра order[i]→order[i+1]
// плюс замыкающее ребро последнего→первого. order обязан быть корректной
// перестановкой размерности m.
func Length(order []int32, m [][]float64) float64 {
	n := len(order)
	total := 0.0
	for i := 0; i < n; i++ {
		total += m[order[i]][order[(i+1)%n]]
	}
	return total
}

// Order возвращает перестановку городов тура. Срез внутренний: читать можно,
// изменять нельзя (инвариант тура).
func (t *Tour) Order() []int32 { return t.order }

// Length возвращает длину тура.
func (t *Tour) Length() float64 { return t.length }

// isPermutation проверяет, что s содержит каждое значение 0..len(s)-1 ровно один раз.
func isPermutation(s []int32) bool {
	seen := make([]bool, len(s))
	for _, v := range s {
		if v < 0 || int(v) >= len(s) || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
