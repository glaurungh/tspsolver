// Package geom вычисляет расстояния TSPLIB и строит полную матрицу расстояний.
// Формулы округления — часть постановки задачи (EUC_2D: round, CEIL_2D: ceil,
// ATT: ceil(sqrt(d²/10))). Внутри алгоритмов длины берутся только из готовой
// матрицы — здесь единственное место с sqrt.
package geom

import (
	"fmt"
	"math"

	"github.com/glaurungh/tspsolver/internal/tsplib"
)

// Dist возвращает расстояние между двумя точками по правилу ewt.
func Dist(x1, y1, x2, y2 float64, ewt tsplib.EdgeWeightType) (float64, error) {
	dx, dy := x1-x2, y1-y2
	switch ewt {
	case tsplib.EUC2D:
		return math.Round(math.Sqrt(dx*dx + dy*dy)), nil
	case tsplib.CEIL2D:
		return math.Ceil(math.Sqrt(dx*dx + dy*dy)), nil
	case tsplib.ATT:
		return math.Ceil(math.Sqrt((dx*dx + dy*dy) / 10)), nil
	default:
		return 0, fmt.Errorf("geom: неизвестный EDGE_WEIGHT_TYPE %q", ewt)
	}
}

// Matrix строит полную симметричную матрицу расстояний n×n (n ≤ 2000 → ≤ 32 МБ).
// Дальнейшие алгоритмы работают только с ней.
func Matrix(coords []tsplib.Point, ewt tsplib.EdgeWeightType) ([][]float64, error) {
	if _, err := Dist(0, 0, 0, 0, ewt); err != nil {
		return nil, err
	}
	n := len(coords)
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			dx, dy := coords[i].X-coords[j].X, coords[i].Y-coords[j].Y
			var d float64
			switch ewt {
			case tsplib.EUC2D:
				d = math.Round(math.Sqrt(dx*dx + dy*dy))
			case tsplib.CEIL2D:
				d = math.Ceil(math.Sqrt(dx*dx + dy*dy))
			case tsplib.ATT:
				d = math.Ceil(math.Sqrt((dx*dx + dy*dy) / 10))
			}
			m[i][j], m[j][i] = d, d
		}
	}
	return m, nil
}
