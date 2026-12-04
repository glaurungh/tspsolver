package exact

import (
	"fmt"
	"math"

	"github.com/glaurungh/tspsolver/internal/tour"
)

// bruteforceMaxN — потолок наивного перебора: 11! ≈ 4·10⁷ перестановок.
const bruteforceMaxN = 12

// Bruteforce решает TSP честным полным перебором перестановок (первый город
// зафиксирован, план §4.5) — для контраста с Held–Karp. Возвращает порядок,
// длину оптимального тура и число просмотренных перестановок (iter).
func Bruteforce(m [][]float64, progress func(done int64)) ([]int32, float64, int64, error) {
	n := len(m)
	if n == 0 {
		return nil, 0, 0, fmt.Errorf("bruteforce: пустая матрица")
	}
	if n > bruteforceMaxN {
		return nil, 0, 0, fmt.Errorf("bruteforce: n=%d > %d — полный перебор не по зубам", n, bruteforceMaxN)
	}
	if n == 1 {
		return []int32{0}, 0, 1, nil
	}

	rest := make([]int32, n-1)
	for i := range rest {
		rest[i] = int32(i + 1)
	}
	bestOrder := make([]int32, n)
	bestOrder[0] = 0
	best := math.Inf(1)
	var count int64

	for {
		count++
		// Длина тура [0, rest..., 0] без промежуточных аллокаций.
		l := m[0][rest[0]]
		for i := 0; i < len(rest)-1; i++ {
			l += m[rest[i]][rest[i+1]]
		}
		l += m[rest[len(rest)-1]][0]
		if l < best {
			best = l
			copy(bestOrder[1:], rest)
		}
		if !nextPerm(rest) {
			break
		}
		if progress != nil && count%1_000_000 == 0 {
			progress(count)
		}
	}

	if _, err := tour.New(bestOrder, m); err != nil {
		return nil, 0, count, err
	}
	return bestOrder, best, count, nil
}

// nextPerm переставляет a к следующей лексикографической перестановке.
// Возвращает false, когда a уже максимальна.
func nextPerm(a []int32) bool {
	i := len(a) - 2
	for i >= 0 && a[i] >= a[i+1] {
		i--
	}
	if i < 0 {
		return false
	}
	j := len(a) - 1
	for a[j] <= a[i] {
		j--
	}
	a[i], a[j] = a[j], a[i]
	for k, l := i+1, len(a)-1; k < l; k, l = k+1, l-1 {
		a[k], a[l] = a[l], a[k]
	}
	return true
}
