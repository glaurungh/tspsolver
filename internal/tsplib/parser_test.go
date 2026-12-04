package tsplib

import (
	"strings"
	"testing"
)

const demoInstance = `NAME : demo
TYPE : TSP
DIMENSION : 3
EDGE_WEIGHT_TYPE : EUC_2D
NODE_COORD_SECTION
1 0 0
2 3 4
3 1 1
EOF
`

// Компактный стиль заголовка без пробелов вокруг двоеточия (как в berlin52),
// плюс город в (0,0) — проверка, что дубликат id ловится не по нулевым координатам.
const compactInstance = `NAME:compact
TYPE:TSP
DIMENSION:2
EDGE_WEIGHT_TYPE:CEIL_2D
NODE_COORD_SECTION
1 5 5
2 0 0
EOF
`

func TestParseInline(t *testing.T) {
	in, err := Parse(strings.NewReader(demoInstance))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if in.Name != "demo" {
		t.Errorf("Name = %q, хочу %q", in.Name, "demo")
	}
	if in.Dimension != 3 {
		t.Errorf("Dimension = %d, хочу 3", in.Dimension)
	}
	if in.EdgeWeightType != EUC2D {
		t.Errorf("EdgeWeightType = %q, хочу %q", in.EdgeWeightType, EUC2D)
	}
	want := []Point{{0, 0}, {3, 4}, {1, 1}}
	for i, p := range want {
		if in.Coords[i] != p {
			t.Errorf("Coords[%d] = %v, хочу %v", i, in.Coords[i], p)
		}
	}
}

func TestParseCompactHeader(t *testing.T) {
	in, err := Parse(strings.NewReader(compactInstance))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if in.Name != "compact" || in.Dimension != 2 || in.EdgeWeightType != CEIL2D {
		t.Fatalf("заголовок разобран неверно: %+v", in)
	}
	if in.Coords[1] != (Point{X: 0, Y: 0}) {
		t.Errorf("Coords[1] = %v, хочу (0,0)", in.Coords[1])
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantSub string
	}{
		{"нет координатной секции",
			"NAME:x\nTYPE:TSP\nDIMENSION:2\nEDGE_WEIGHT_TYPE:EUC_2D\nEOF\n",
			"NODE_COORD_SECTION"},
		{"неподдерживаемый TYPE",
			"NAME:x\nTYPE:TSPX\nDIMENSION:2\nEDGE_WEIGHT_TYPE:EUC_2D\nNODE_COORD_SECTION\n1 0 0\n2 1 1\nEOF\n",
			"TYPE"},
		{"неподдерживаемый EDGE_WEIGHT_TYPE",
			"NAME:x\nTYPE:TSP\nDIMENSION:2\nEDGE_WEIGHT_TYPE:GEO\nNODE_COORD_SECTION\n1 0 0\n2 1 1\nEOF\n",
			"EDGE_WEIGHT_TYPE"},
		{"мало городов",
			"NAME:x\nTYPE:TSP\nDIMENSION:3\nEDGE_WEIGHT_TYPE:EUC_2D\nNODE_COORD_SECTION\n1 0 0\n2 1 1\nEOF\n",
			"городов 2, ожидалось 3"},
		{"мусор в секции координат",
			"NAME:x\nTYPE:TSP\nDIMENSION:2\nEDGE_WEIGHT_TYPE:EUC_2D\nNODE_COORD_SECTION\n1 0\nEOF\n",
			"id x y"},
		{"дубликат города",
			"NAME:x\nTYPE:TSP\nDIMENSION:2\nEDGE_WEIGHT_TYPE:EUC_2D\nNODE_COORD_SECTION\n1 0 0\n1 1 1\nEOF\n",
			"дважды"},
		{"плохая DIMENSION",
			"NAME:x\nTYPE:TSP\nDIMENSION:abc\nEDGE_WEIGHT_TYPE:EUC_2D\nNODE_COORD_SECTION\n1 0 0\nEOF\n",
			"DIMENSION"},
		{"координаты раньше DIMENSION",
			"NAME:x\nTYPE:TSP\nEDGE_WEIGHT_TYPE:EUC_2D\nNODE_COORD_SECTION\n1 0 0\nEOF\n",
			"DIMENSION"},
		{"файл оборван",
			"NAME:x\nTYPE:TSP\nDIMENSION:2\nEDGE_WEIGHT_TYPE:EUC_2D\nNODE_COORD_SECTION\n1 0 0\n",
			"оборван"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(c.input))
			if err == nil {
				t.Fatalf("ожидал ошибку, её нет")
			}
			if !strings.Contains(err.Error(), c.wantSub) {
				t.Fatalf("ошибка %q не содержит %q", err.Error(), c.wantSub)
			}
		})
	}
}

func TestTakeFirst(t *testing.T) {
	in, err := Parse(strings.NewReader(demoInstance))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	sliced, err := in.TakeFirst(2)
	if err != nil {
		t.Fatalf("TakeFirst(2): %v", err)
	}
	if sliced.Dimension != 2 || len(sliced.Coords) != 2 || sliced.Name != "demo" {
		t.Fatalf("срез испорчен: %+v", sliced)
	}
	if sliced.Coords[1] != (Point{X: 3, Y: 4}) {
		t.Errorf("Coords[1] = %v, хочу (3,4)", sliced.Coords[1])
	}
	if _, err := in.TakeFirst(0); err == nil {
		t.Error("TakeFirst(0): ожидалась ошибка")
	}
	if _, err := in.TakeFirst(4); err == nil {
		t.Error("TakeFirst(4): ожидалась ошибка")
	}
}

func TestOptimum(t *testing.T) {
	for name, want := range map[string]int64{
		"eil51": 426, "berlin52": 7542, "kroA100": 21282, "unknownXX": -1,
	} {
		if got := Optimum(name); got != want {
			t.Errorf("Optimum(%q) = %d, хочу %d", name, got, want)
		}
	}
}
