package domain

import "math"

func normalize(s Signal, target float64) float64 {
	var peak float64
	for _, v := range s.Values {
		peak = max(peak, math.Abs(v))
	}
	if target == 0 || peak == 0 {
		return 1
	}
	factor := min(target/peak, 8)
	for i := range s.Values {
		s.Values[i] *= factor
	}
	return factor
}
