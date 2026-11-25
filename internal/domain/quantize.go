package domain

import "math"

func toPCM(v float64) int16 { return int16(max(-32768, min(32767, math.Round(v*32768)))) }
func quantized(s Signal) Signal {
	for i := range s.Values {
		s.Values[i] = float64(toPCM(s.Values[i])) / 32768
	}
	return s
}
