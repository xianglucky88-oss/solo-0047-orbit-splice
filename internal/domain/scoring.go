package domain

import "math"

type Quality struct{ Jump, Slope, ContextDelta, OverlapRMS, Score float64 }

func evaluate(s Signal, p Range, r Request) Quality {
	n := r.Context
	jump, slope := steps(s, p.Start, p.End-1)
	delta := mismatch(s, p.Start, p.End-n, n)
	q := Quality{Jump: jump, Slope: slope, ContextDelta: delta}
	if r.Fade > 0 {
		length := min(r.Fade, 32)
		var sum float64
		for k := range length {
			i := k * (r.Fade - 1) / (length - 1)
			for c := range s.Format.Channels {
				d := s.at(p.End-r.Fade+i, c) - s.at(p.Start+i, c)
				sum += d * d
			}
		}
		q.OverlapRMS = math.Sqrt(sum / float64(length*s.Format.Channels))
		q.Score = q.OverlapRMS + delta/2 + jump/16 + slope/32
	} else {
		q.Score = jump + slope/2 + delta/2
	}
	return q
}
