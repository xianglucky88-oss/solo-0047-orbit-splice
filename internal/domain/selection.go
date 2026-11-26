package domain

import "fmt"

type Choice struct {
	Span      Range
	Quality   Quality
	Evaluated int
}

func selectLoop(s Signal, r Request) (Choice, error) {
	var best Choice
	for a := r.Start.First; a <= r.Start.Last; a++ {
		for b := r.End.First; b <= r.End.Last; b++ {
			p, ok := candidate(a, b, r)
			if !ok || !intervalReliable(r.reliable, p) {
				continue
			}
			q := evaluate(s, p, r)
			if best.Evaluated == 0 || q.Score < best.Quality.Score {
				best.Span, best.Quality = p, q
			}
			best.Evaluated++
		}
	}
	if best.Evaluated == 0 {
		return best, fmt.Errorf("no candidate fits the requested period and context")
	}
	return best, nil
}
