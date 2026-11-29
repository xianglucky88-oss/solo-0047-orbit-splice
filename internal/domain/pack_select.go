package domain

import (
	"fmt"
	"math"
	"sort"
)

// packChoice is one accepted combination of variants.
type packChoice struct {
	variants []*variant
	gains    []float64
	score    float64
	indices  []int // candidate position inside each contributing region
}

// orderedCandidate keeps the original submission index alongside the variant
// so branch-and-bound can visit candidates by score while tie-breaks still use
// the original submission order.
type orderedCandidate struct {
	variant *variant
	index   int
}

// buildVariants enumerates every candidate per region once, splicing the loop
// for each so feasibility tests only re-apply gains. Candidates whose own
// samples cannot reach the peak envelope with any legal gain are dropped. The
// result per region is sorted by ascending seam score.
func buildVariants(s Signal, regions []RegionSpec, req PackRequest) ([][]orderedCandidate, error) {
	all := make([][]orderedCandidate, len(regions))
	for i, spec := range regions {
		candidates, err := regionCandidates(s, spec)
		if err != nil {
			return nil, fmt.Errorf("region %d: %w", i, err)
		}
		for index, cand := range candidates {
			clip := splice(s, cand.span, spec.Fade)
			peak := 0.0
			for _, value := range clip.Values {
				peak = max(peak, math.Abs(value))
			}
			v := &variant{
				region:    i,
				span:      cand.span,
				quality:   cand.quality,
				clip:      clip,
				floatPeak: peak,
			}
			if selfFeasible(v, req) {
				all[i] = append(all[i], orderedCandidate{variant: v, index: index})
			}
		}
		if len(all[i]) == 0 {
			return nil, fmt.Errorf("region %d: no candidate can reach the peak bounds", i)
		}
		sort.SliceStable(all[i], func(a, b int) bool {
			return all[i][a].variant.quality.Score < all[i][b].variant.quality.Score
		})
	}
	return all, nil
}

// selfFeasible reports whether some gain in (0,8] can place this variant's own
// peak inside the requested integer envelope after quantization.
func selfFeasible(v *variant, req PackRequest) bool {
	if v.floatPeak <= 0 {
		return false
	}
	boxes, ok := peakBoxes([]*variant{v}, req)
	if !ok {
		return false
	}
	return boxes[0].lo <= boxes[0].hi
}

// selectPack finds the lowest-scoring feasible combination of exactly
// req.Count variants. Branch-and-bound walks candidates in ascending score and
// prunes a branch once the smallest achievable completion cannot beat the
// incumbent. Equal-score feasible combinations are resolved by the
// submission-order lexicographic rule on region, start frame and end frame.
func selectPack(all [][]orderedCandidate, req PackRequest) (packChoice, error) {
	best := packChoice{score: math.Inf(1)}
	picked := make([]*variant, 0, req.Count)
	indices := make([]int, 0, req.Count)

	var walk func(region int, accumulated float64)
	walk = func(region int, accumulated float64) {
		needed := req.Count - len(picked)
		if needed == 0 {
			evaluateCombination(picked, indices, accumulated, req, &best)
			return
		}
		remaining := len(all) - region
		if remaining < needed {
			return
		}
		// Cheapest completion: take the best candidate from the needed
		// regions with the smallest minima among those still reachable.
		bound := accumulated + bestCompletion(all, region, needed)
		if bound > best.score+1e-12 {
			return
		}
		// Skip this region so lower region indices are explored first.
		walk(region+1, accumulated)
		for _, cand := range all[region] {
			// Lower bound for taking this candidate.
			if accumulated+cand.variant.quality.Score+
				bestCompletion(all, region+1, needed-1) > best.score+1e-12 {
				continue
			}
			picked = append(picked, cand.variant)
			indices = append(indices, cand.index)
			walk(region+1, accumulated+cand.variant.quality.Score)
			picked = picked[:len(picked)-1]
			indices = indices[:len(indices)-1]
		}
	}
	walk(0, 0)

	if math.IsInf(best.score, 1) {
		return best, fmt.Errorf("no combination of %d variants satisfies the peak and seam constraints", req.Count)
	}
	return best, nil
}

// bestCompletion returns the sum of the count smallest per-region minimum
// scores among regions [start, end). Each region is sorted, so its minimum is
// its first element.
func bestCompletion(all [][]orderedCandidate, start, count int) float64 {
	if count == 0 {
		return 0
	}
	minima := make([]float64, 0, len(all)-start)
	for r := start; r < len(all); r++ {
		minima = append(minima, all[r][0].variant.quality.Score)
	}
	sort.Float64s(minima)
	if len(minima) < count {
		return math.Inf(1)
	}
	sum := 0.0
	for _, v := range minima[:count] {
		sum += v
	}
	return sum
}

func evaluateCombination(picked []*variant, indices []int, score float64, req PackRequest, best *packChoice) {
	if score > best.score+1e-12 {
		return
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
	if score < best.score-1e-12 || lexicographicallyEarlier(choice, *best) {
		*best = choice
	}
}

// lexicographicallyEarlier compares two equal-length combinations by region
// sequence, then start frame, then end frame.
func lexicographicallyEarlier(a, b packChoice) bool {
	for k := range a.variants {
		ra, rb := a.variants[k], b.variants[k]
		if ra.region != rb.region {
			return ra.region < rb.region
		}
		if ra.span.Start != rb.span.Start {
			return ra.span.Start < rb.span.Start
		}
		if ra.span.End != rb.span.End {
			return ra.span.End < rb.span.End
		}
	}
	return false
}
