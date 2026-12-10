package analyzer

// GreaterThan повертає новий зріз лише з тими висотами, що більші за limit.
// Вхідний зріз не змінюється; порядок значень зберігається.
func GreaterThan(heights []float64, limit float64) []float64 {
	result := make([]float64, 0)
	for _, h := range heights {
		if h > limit {
			result = append(result, h)
		}
	}
	return result
}
