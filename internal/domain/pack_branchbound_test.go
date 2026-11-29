package domain

import "testing"

// bruteForcePack recomputes the optimum by evaluating every combination,
// without branch-and-bound, to cross-check selectPack.
func bruteForcePack(all [][]orderedCandidate, req PackRequest) (packChoice, bool) {
	best := packChoice{score: 1e300}
	picked := make([]*variant, 0, req.Count)
	indices := make([]int, 0, req.Count)
	var walk func(region int)
	walk = func(region int) {
		if len(picked) == req.Count {
			score := 0.0
			for _, v := range picked {
				score += v.quality.Score
			}
			full := newFitEngine(picked, req)
			gains, ok := full.fittedGain(picked)
			if !ok {
				return
			}
			choice := packChoice{
				variants: append([]*variant(nil), picked...),
				gains:    gains,
				score:    score,
				indices:  append([]int(nil), indices...),
			}
			if score < best.score-1e-12 ||
				(scoreWithin(score, best.score) && lexicographicallyEarlier(choice, best)) {
				best = choice
			}
			return
		}
		if len(all)-region < req.Count-len(picked) {
			return
		}
		walk(region + 1)
		for _, cand := range all[region] {
			picked = append(picked, cand.variant)
			indices = append(indices, cand.index)
			walk(region + 1)
			picked = picked[:len(picked)-1]
			indices = indices[:len(indices)-1]
		}
	}
	walk(0)
	return best, best.score < 1e200
}

func scoreWithin(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= 1e-12
}

func TestBranchAndBoundMatchesBruteForce(t *testing.T) {
	for _, seed := range []int64{1, 2, 3, 4, 5} {
		wav := synthWAV(nil, 22050, 2, 300, seed)
		specs := make([]RegionSpec, 5)
		for i := range specs {
			lo, hi := i*60, (i+1)*60
			specs[i] = RegionSpec{
				Lower: lo, Upper: hi,
				Start:     Window{First: lo + 2, Last: lo + 5},
				End:       Window{First: hi - 5, Last: hi - 2},
				MinPeriod: 30, MaxPeriod: 70, Fade: 2, Context: 2,
			}
		}
		req := PackRequest{
			WAV: wav, Regions: specs, Count: 3,
			MinPeak: 100, MaxPeak: 20000, MaxSeamGap: 800,
		}
		source, err := decode(wav)
		if err != nil {
			t.Fatal(err)
		}
		all, err := buildVariants(source, specs, req)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		got, err := selectPack(all, req)
		if err != nil {
			t.Fatalf("seed %d select: %v", seed, err)
		}
		want, ok := bruteForcePack(all, req)
		if !ok {
			t.Fatalf("seed %d brute force found nothing", seed)
		}
		if !scoreWithin(got.score, want.score) {
			t.Fatalf("seed %d score %v != brute %v", seed, got.score, want.score)
		}
		for k := range got.variants {
			g, w := got.variants[k], want.variants[k]
			if g.region != w.region || g.span.Start != w.span.Start || g.span.End != w.span.End {
				t.Fatalf("seed %d tiebreak mismatch at %d: got r%d[%d,%d] want r%d[%d,%d]",
					seed, k, g.region, g.span.Start, g.span.End, w.region, w.span.Start, w.span.End)
			}
		}
	}
}
