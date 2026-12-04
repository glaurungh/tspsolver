// Package tour представляет замкнутый маршрут и его длину по готовой матрице
// расстояний. Инварианты пакета (защищаются тестами, AGENTS.md §4 правило 4):
// order — всегда корректная перестановка 0..n-1; pos синхронен с order.
package tour

import (
	"fmt"
)

// Tour — тур: order — перестановка городов, length — кэш длины по матрице,
// pos[city] — текущая позиция города в order.
type Tour struct {
	order  []int32
	length float64
	pos    []int32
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
	t := &Tour{order: o, length: Length(o, m), pos: make([]int32, len(o))}
	for i, city := range o {
		t.pos[city] = int32(i)
	}
	return t, nil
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

// Pos возвращает текущую позицию города city в туре.
func (t *Tour) Pos(city int32) int32 { return t.pos[city] }

// Len возвращает число городов в туре.
func (t *Tour) Len() int { return len(t.order) }

// ApplyTwoOpt выполняет 2-opt ход: разворачивает отрезок order[i+1..j]
// (требуется i < j), добавляя delta к длине. Вызывающий код обязан вычислить
// delta по новым рёбрам (order[i], order[j]) и (order[i+1], order[j+1 mod n]).
// pos синхронизируется за O(длины отрезка).
func (t *Tour) ApplyTwoOpt(i, j int, delta float64) {
	if i > j {
		i, j = j, i
	}
	o := t.order
	for k, l := i+1, j; k < l; k, l = k+1, l-1 {
		o[k], o[l] = o[l], o[k]
	}
	for p := i + 1; p <= j; p++ {
		t.pos[o[p]] = int32(p)
	}
	t.length += delta
}

// ApplyOrOpt переносит отрезок длины segLen, начинающийся в позиции start
// (отсчёт по кругу), в позицию после города order[insertIdx] — insertIdx
// задаётся в текущем порядке, город не должен лежать внутри отрезка.
// Перестраивает order и pos за O(n): улучшающих ходов Or-opt немного,
// а проверки дельты в поиске остаются O(1).
func (t *Tour) ApplyOrOpt(start, segLen, insertIdx int, delta float64) {
	n := len(t.order)
	seg := make([]int32, segLen)
	inSeg := make([]bool, n)
	for k := 0; k < segLen; k++ {
		c := t.order[(start+k)%n]
		seg[k] = c
		inSeg[c] = true
	}
	fresh := make([]int32, 0, n)
	for idx, city := range t.order {
		if inSeg[city] {
			continue
		}
		fresh = append(fresh, city)
		if idx == insertIdx {
			fresh = append(fresh, seg...)
		}
	}
	copy(t.order, fresh)
	for p, city := range t.order {
		t.pos[city] = int32(p)
	}
	t.length += delta
}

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
