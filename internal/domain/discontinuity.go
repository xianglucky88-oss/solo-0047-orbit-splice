package domain

import "math"

func steps(s Signal, head, tail int) (jump, slope float64) {
	for c := range s.Format.Channels {
		a, b := s.at(head, c), s.at(tail, c)
		jump = max(jump, math.Abs(a-b))
		before := b - s.at(tail-1, c)
		after := s.at(head+1, c) - a
		slope = max(slope, math.Abs(after-before))
	}
	return jump, slope
}
