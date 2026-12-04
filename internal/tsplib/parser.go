// Package tsplib читает инстансы формата TSPLIB (только TYPE: TSP с секцией
// координат) и хранит таблицу известных оптимумов.
package tsplib

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// EdgeWeightType — правило вычисления расстояний (поле EDGE_WEIGHT_TYPE).
// Округление — часть постановки задачи, «улучшать» его нельзя.
type EdgeWeightType string

const (
	// EUC2D — round(sqrt(dx²+dy²)).
	EUC2D EdgeWeightType = "EUC_2D"
	// CEIL2D — ceil(sqrt(dx²+dy²)).
	CEIL2D EdgeWeightType = "CEIL_2D"
	// ATT — ceil(sqrt((dx²+dy²)/10)), псевдоевклидово.
	ATT EdgeWeightType = "ATT"
)

// Point — координата города на плоскости.
type Point struct {
	X, Y float64
}

// Instance — разобранный TSPLIB-инстанс. Coords[i] — координаты города i
// (0-based; в файле города нумеруются с 1).
type Instance struct {
	Name           string
	Dimension      int
	EdgeWeightType EdgeWeightType
	Coords         []Point
}

// Load читает и разбирает TSPLIB-инстанс из файла path.
func Load(path string) (*Instance, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("tsplib: открыть %s: %w", path, err)
	}
	defer f.Close()
	in, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("tsplib: %s: %w", path, err)
	}
	return in, nil
}

// Parse разбирает инстанс из r: строки заголовка «KEY: VALUE», затем секция
// NODE_COORD_SECTION со строками «id x y», затем EOF.
func Parse(r io.Reader) (*Instance, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	in := &Instance{}
	coordSec := false
	var seen []bool
	filled := 0

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		upper := strings.ToUpper(line)

		if upper == "EOF" {
			if !coordSec {
				return nil, fmt.Errorf("нет секции NODE_COORD_SECTION")
			}
			if filled != in.Dimension {
				return nil, fmt.Errorf("городов %d, ожидалось %d", filled, in.Dimension)
			}
			return in, nil
		}

		if !coordSec {
			if upper == "NODE_COORD_SECTION" {
				if in.Dimension <= 0 {
					return nil, fmt.Errorf("секция координат раньше DIMENSION")
				}
				in.Coords = make([]Point, in.Dimension)
				seen = make([]bool, in.Dimension)
				coordSec = true
				continue
			}
			key, value, ok := splitHeader(line)
			if !ok {
				return nil, fmt.Errorf("строка заголовка без \":\": %q", line)
			}
			switch strings.ToUpper(key) {
			case "NAME":
				in.Name = value
			case "TYPE":
				if strings.ToUpper(value) != "TSP" {
					return nil, fmt.Errorf("неподдерживаемый TYPE %q (нужен TSP)", value)
				}
			case "DIMENSION":
				d, err := strconv.Atoi(value)
				if err != nil || d <= 0 {
					return nil, fmt.Errorf("плохая DIMENSION %q", value)
				}
				in.Dimension = d
			case "EDGE_WEIGHT_TYPE":
				ewt := EdgeWeightType(strings.ToUpper(value))
				switch ewt {
				case EUC2D, CEIL2D, ATT:
					in.EdgeWeightType = ewt
				default:
					return nil, fmt.Errorf("неподдерживаемый EDGE_WEIGHT_TYPE %q", value)
				}
			default:
				// COMMENT и прочие незнакомые поля пропускаем.
			}
			continue
		}

		// Секция координат: «id x y».
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("строка координат %q: ожидалось \"id x y\"", line)
		}
		id, err := strconv.Atoi(fields[0])
		if err != nil || id < 1 || id > in.Dimension {
			return nil, fmt.Errorf("плохой id города в строке %q", line)
		}
		if seen[id-1] {
			return nil, fmt.Errorf("город %d встречается дважды", id)
		}
		x, errX := strconv.ParseFloat(fields[1], 64)
		y, errY := strconv.ParseFloat(fields[2], 64)
		if errX != nil || errY != nil {
			return nil, fmt.Errorf("плохие координаты в строке %q", line)
		}
		in.Coords[id-1] = Point{X: x, Y: y}
		seen[id-1] = true
		filled++
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("чтение: %w", err)
	}
	return nil, fmt.Errorf("файл оборван: нет EOF")
}

// TakeFirst возвращает срез первых k городов (кросс-проверки точных алгоритмов
// на реальных данных). Имя инстанса сохраняется — срез остаётся частью исходного.
func (in *Instance) TakeFirst(k int) (*Instance, error) {
	if k < 1 || k > in.Dimension {
		return nil, fmt.Errorf("take-first %d вне диапазона 1..%d", k, in.Dimension)
	}
	return &Instance{
		Name:           in.Name,
		Dimension:      k,
		EdgeWeightType: in.EdgeWeightType,
		Coords:         append([]Point(nil), in.Coords[:k]...),
	}, nil
}

// splitHeader делит строку «KEY : VALUE» по первому двоеточию.
func splitHeader(line string) (key, value string, ok bool) {
	i := strings.Index(line, ":")
	if i < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:]), true
}

// InstanceName извлекает имя инстанса из пути файла (без каталога и .tsp):
// имя нужно для поиска оптимума в таблице.
func InstanceName(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
