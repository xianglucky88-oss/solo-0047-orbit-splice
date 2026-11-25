package domain

import "math"

func windowLevel(s Signal, start, length, channel int) float64 {
	var squares float64
	for i := range length {
		v := s.at(start+i, channel)
		squares += v * v
	}
	return math.Sqrt(squares / float64(length))
}
func mismatch(s Signal, x, y, n int) float64 {
	var worst float64
	for c := range s.Format.Channels {
		worst = max(worst, math.Abs(windowLevel(s, x, n, c)-windowLevel(s, y, n, c)))
	}
	return worst
}
