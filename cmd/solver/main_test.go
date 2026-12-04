package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

func closeEnough(a, b float64) bool { return math.Abs(a-b) <= 1e-6 }

// tmpTSP пишет минимальный инстанс-прямоугольник 4×3 (4 города) и возвращает путь.
// Прямоугольник, а не квадрат: у квадрата 2×2 все пары расстояний = 1 (округление
// съедает диагональ), и оптимальных туров слишком много для строгой проверки.
func tmpTSP(t *testing.T) string {
	t.Helper()
	path := t.TempDir() + "/tmpdemo.tsp"
	content := "NAME : tmpdemo\nTYPE : TSP\nDIMENSION : 4\nEDGE_WEIGHT_TYPE : EUC_2D\nNODE_COORD_SECTION\n1 0 0\n2 4 0\n3 4 3\n4 0 3\nEOF\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("tmpTSP: %v", err)
	}
	return path
}

// Двум строкам протокола быть: meta первой, result последней (Приложение B).
func TestRunProtocol(t *testing.T) {
	path := tmpTSP(t)
	var buf bytes.Buffer
	if err := run([]string{"-algo", "exact", "-instance", path, "-seed", "7", "-time-limit", "3s"}, &buf); err != nil {
		t.Fatalf("run: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("строк %d, хочу 2 (meta, result): %q", len(lines), buf.String())
	}

	var meta map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &meta); err != nil {
		t.Fatalf("meta не JSON: %v", err)
	}
	if meta["type"] != "meta" || meta["algo"] != "exact" || meta["instance"] != "tmpdemo" {
		t.Errorf("meta неверна: %v", meta)
	}
	if meta["seed"] != float64(7) || meta["n"] != float64(4) || meta["budget_ms"] != float64(3000) {
		t.Errorf("meta-числа неверны: %v", meta)
	}
	if p, ok := meta["params"].(map[string]any); !ok || len(p) != 0 {
		t.Errorf("params не пустая карта: %v", meta["params"])
	}

	var res map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &res); err != nil {
		t.Fatalf("result не JSON: %v", err)
	}
	if res["type"] != "result" || res["algo"] != "exact" || res["instance"] != "tmpdemo" {
		t.Errorf("result неверен: %v", res)
	}
	// Прямоугольник 4×3: оптимум — периметр 14; оптимум неизвестен таблице.
	if !closeEnough(res["best"].(float64), 14) {
		t.Errorf("best = %v, хочу 14", res["best"])
	}
	if res["opt"] != float64(-1) || res["gap_pct"] != float64(-1) {
		t.Errorf("opt/gap для неизвестного инстанса: %v / %v", res["opt"], res["gap_pct"])
	}
	rawTour, ok := res["tour"].([]any)
	if !ok || len(rawTour) != 4 {
		t.Fatalf("tour неверен: %v", res["tour"])
	}
	// Оптимум — периметр в любом из двух направлений; старт — город 0.
	if rawTour[0] != float64(0) ||
		!(rawTour[1] == float64(1) && rawTour[2] == float64(2) && rawTour[3] == float64(3)) &&
			!(rawTour[1] == float64(3) && rawTour[2] == float64(2) && rawTour[3] == float64(1)) {
		t.Errorf("tour = %v, хочу периметр 0-1-2-3 или 0-3-2-1", rawTour)
	}
	if gh, _ := res["git_hash"].(string); gh == "" {
		t.Error("git_hash пуст")
	}
}

// DoD M0: валидный JSONL на реальном eil51 (алгоритм-заглушка ls), opt из таблицы.
func TestRunEil51(t *testing.T) {
	var buf bytes.Buffer
	if err := run([]string{"-algo", "ls", "-instance", "../../data/eil51.tsp", "-seed", "1"}, &buf); err != nil {
		t.Fatalf("run: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("строк %d, хочу 2", len(lines))
	}
	var meta, res map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &meta); err != nil {
		t.Fatalf("meta не JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &res); err != nil {
		t.Fatalf("result не JSON: %v", err)
	}
	if meta["n"] != float64(51) || meta["instance"] != "eil51" {
		t.Errorf("meta: %v", meta)
	}
	if res["opt"] != float64(426) {
		t.Errorf("opt = %v, хочу 426", res["opt"])
	}
	best := res["best"].(float64)
	if best <= 0 || closeEnough(res["gap_pct"].(float64), -1) {
		t.Errorf("best/gap не согласованы: %v / %v", res["best"], res["gap_pct"])
	}
	rawTour, _ := res["tour"].([]any)
	if len(rawTour) != 51 {
		t.Fatalf("tour длиной %d, хочу 51", len(rawTour))
	}
	seen := make(map[float64]bool)
	for _, v := range rawTour {
		city, ok := v.(float64)
		if !ok || city < 0 || city >= 51 {
			t.Fatalf("tour не перестановка 0..50: %v", rawTour)
		}
		if seen[city] {
			t.Fatalf("город %v повторяется: %v", city, rawTour)
		}
		seen[city] = true
	}
}

// Смок §3.2 в юнит-виде: длины exact и bruteforce на одном срезе обязаны
// совпасть. Срез 10 городов, чтобы дефолтный go test оставался быстрым
// (полный смок с k=12 прогоняется вручную, см. отчёт вехи).
func TestRunExactEqualsBruteforce(t *testing.T) {
	exactBest := bestOf(t, "exact", 10)
	bfBest := bestOf(t, "bruteforce", 10)
	if !closeEnough(exactBest, bfBest) {
		t.Fatalf("длины разошлись: exact %v != bruteforce %v", exactBest, bfBest)
	}
	if exactBest <= 0 {
		t.Fatalf("best = %v", exactBest)
	}
}

func bestOf(t *testing.T, algo string, k int) float64 {
	t.Helper()
	var buf bytes.Buffer
	args := []string{"-algo", algo, "-instance", "../../data/eil51.tsp", "-seed", "1", "-take-first", fmt.Sprintf("%d", k)}
	if err := run(args, &buf); err != nil {
		t.Fatalf("run(%s): %v", algo, err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("строк %d, хочу 2", len(lines))
	}
	var res map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &res); err != nil {
		t.Fatalf("result не JSON: %v", err)
	}
	return res["best"].(float64)
}

func TestRunTakeFirst(t *testing.T) {
	var buf bytes.Buffer
	if err := run([]string{"-algo", "exact", "-instance", "../../data/eil51.tsp", "-seed", "1", "-take-first", "12"}, &buf); err != nil {
		t.Fatalf("run: %v", err)
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(strings.Split(strings.TrimSpace(buf.String()), "\n")[0]), &meta); err != nil {
		t.Fatalf("meta не JSON: %v", err)
	}
	if meta["n"] != float64(12) || meta["instance"] != "eil51" {
		t.Errorf("n/instance после take-first: %v", meta)
	}
}

// §11 M4+: мониторинг разнообразия печатается в progress-строке (diversity).
func TestRunGaDiversityInProgress(t *testing.T) {
	path := tmpTSP(t)
	var buf bytes.Buffer
	if err := run([]string{"-algo", "ga", "-instance", path, "-seed", "1",
		"-time-limit", "300ms", "-progress"}, &buf); err != nil {
		t.Fatalf("run: %v", err)
	}
	sawProgress, sawDiversity := false, false
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("не JSON: %v", err)
		}
		if obj["type"] == "progress" {
			sawProgress = true
			if _, ok := obj["diversity"]; ok {
				sawDiversity = true
			}
			if d, ok := obj["diversity"].(float64); ok && (d < 0 || d > 1) {
				t.Errorf("diversity = %v вне [0,1]", d)
			}
		}
	}
	if !sawProgress || !sawDiversity {
		t.Fatalf("нет progress-строк с diversity: sawProgress=%v sawDiversity=%v", sawProgress, sawDiversity)
	}
}

func TestRunErrors(t *testing.T) {
	path := tmpTSP(t)
	cases := []struct {
		name string
		args []string
	}{
		{"нет seed", []string{"-algo", "exact", "-instance", path}},
		{"нет algo", []string{"-instance", path, "-seed", "1"}},
		{"нет instance", []string{"-algo", "exact", "-seed", "1"}},
		{"плохой algo", []string{"-algo", "magic", "-instance", path, "-seed", "1"}},
		{"битый params", []string{"-algo", "exact", "-instance", path, "-seed", "1", "-params", "{"}},
		{"нет файла", []string{"-algo", "exact", "-instance", "нет_такого.tsp", "-seed", "1"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := run(c.args, &buf); err == nil {
				t.Fatalf("ожидалась ошибка, её нет; вывод: %q", buf.String())
			}
			if buf.String() != "" {
				t.Errorf("при ошибке stdout должен быть пуст, там: %q", buf.String())
			}
		})
	}
}
