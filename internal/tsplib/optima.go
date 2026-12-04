package tsplib

// optima — встроенная таблица известных оптимумов TSPLIB (plan.md, Приложение A).
var optima = map[string]int64{
	"eil51":    426,
	"berlin52": 7542,
	"kroA100":  21282,
	"lin105":   14379,
	"a280":     2579,
	"pcb442":   50778,
	"att532":   27686,
	"pr1002":   259045,
}

// Optimum возвращает известный оптимум инстанса по имени (например, "eil51")
// или -1, если оптимум неизвестен.
func Optimum(instanceName string) int64 {
	if v, ok := optima[instanceName]; ok {
		return v
	}
	return -1
}
