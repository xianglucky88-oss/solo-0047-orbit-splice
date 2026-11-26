package domain

import "math"

func steps(s Signal, head, tail int) (jump, slope float64) {
	if s.Size <= 0 {
		return 0, 0
	}
	for c := range s.Format.Channels {
		a, b := s.at(head, c), s.at(tail, c)
		jump = max(jump, math.Abs(a-b))
		beforeFrame := (tail - 1 + s.Size) % s.Size
		afterFrame := (head + 1) % s.Size
		before := b - s.at(beforeFrame, c)
		after := s.at(afterFrame, c) - a
		slope = max(slope, math.Abs(after-before))
	}
	return jump, slope
}
