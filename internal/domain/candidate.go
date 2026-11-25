package domain

type Range struct{ Start, End, Frames int }

func candidate(a, b int, r Request) (Range, bool) {
	span := b - a
	period := span - r.Fade
	if span < 2*max(r.Fade, r.Context) || period < r.MinPeriod || period > r.MaxPeriod {
		return Range{}, false
	}
	return Range{a, b, period}, true
}
