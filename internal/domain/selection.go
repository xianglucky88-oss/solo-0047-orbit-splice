package domain

import "fmt"

type Choice struct {
	Span      Range
	Quality   Quality
	Evaluated int
	Plan      *protectPlan `json:"-"`
}

func selectLoop(s Signal, r Request) (Choice, error) {
	var best Choice
	var lastErr error
	evaluated := 0
	for a := r.Start.First; a <= r.Start.Last; a++ {
		for b := r.End.First; b <= r.End.Last; b++ {
			p, ok := candidate(a, b, r)
			if !ok {
				continue
			}
			evaluated++
			var plan *protectPlan
			if r.Protection != nil {
				pl, err := solveProtection(s, p, r)
				if err != nil {
					lastErr = err
					continue
				}
				plan = pl
			}
			q := evaluate(s, p, r)
			if best.Evaluated == 0 || q.Score < best.Quality.Score {
				best.Span, best.Quality, best.Plan = p, q, plan
			}
		}
	}
	best.Evaluated = evaluated
	if best.Span.Frames == 0 && evaluated == 0 {
		return best, fmt.Errorf("no candidate fits the requested period and context")
	}
	if best.Span.Frames == 0 {
		if lastErr != nil {
			return best, fmt.Errorf("no candidate satisfies protection constraints: %w", lastErr)
		}
		return best, fmt.Errorf("no candidate fits the requested period and context")
	}
	return best, nil
}
