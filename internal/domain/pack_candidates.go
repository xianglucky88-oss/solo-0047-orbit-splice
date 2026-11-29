package domain

import "fmt"

// regionCandidates evaluates every endpoint pair inside one region's search
// windows, reusing the single-build candidate conditions and seam scoring.
func regionCandidates(s Signal, spec RegionSpec) ([]regionCandidate, error) {
	req := regionRequest(spec)
	var out []regionCandidate
	for a := spec.Start.First; a <= spec.Start.Last; a++ {
		for b := spec.End.First; b <= spec.End.Last; b++ {
			span, ok := candidate(a, b, req)
			if !ok {
				continue
			}
			out = append(out, regionCandidate{
				span:    span,
				quality: evaluate(s, span, req),
			})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no candidate fits the requested period and context")
	}
	return out, nil
}

func regionRequest(spec RegionSpec) Request {
	return Request{
		Start:     spec.Start,
		End:       spec.End,
		MinPeriod: spec.MinPeriod,
		MaxPeriod: spec.MaxPeriod,
		Fade:      spec.Fade,
		Context:   spec.Context,
	}
}

type regionCandidate struct {
	span    Range
	quality Quality
}
