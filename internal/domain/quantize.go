package domain

import "math"

func toPCM(v float64) int16 { return int16(max(-32768, min(32767, math.Round(v*32768)))) }
func quantized(s Signal) Signal {
	codes := make([]int16, len(s.Values))
	for i := range s.Values {
		raw := toPCM(s.Values[i])
		s.Values[i] = float64(raw) / 32768
		codes[i] = raw
	}
	s.Codes = codes
	return s
}
