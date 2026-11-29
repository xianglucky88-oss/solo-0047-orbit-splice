package domain

import "math"

// fitEngine precomputes the seam topology once for a pack build so that both
// continuous partial pruning and exact integer fitting share it.
type fitEngine struct {
	req   PackRequest
	seams []seam
}

type seam struct {
	a, b    int
	channel int
	ua, ub  float64 // endpoint samples in PCM units
}

func newFitEngine(variants []*variant, req PackRequest) *fitEngine {
	return &fitEngine{req: req, seams: buildSeams(variants)}
}

func buildSeams(variants []*variant) []seam {
	ch := variants[0].clip.Format.Channels
	var seams []seam
	for i, tail := range variants {
		for j, head := range variants {
			for c := 0; c < ch; c++ {
				seams = append(seams, seam{
					a: i, b: j, channel: c,
					ua: tail.clip.at(tail.clip.Size-1, c) * 32768,
					ub: head.clip.at(0, c) * 32768,
				})
			}
		}
	}
	return seams
}

// productRange returns the range spanned by u*x for x inside [box.lo, box.hi].
func productRange(u float64, box gainBox) (float64, float64) {
	a, b := u*box.lo, u*box.hi
	return min(a, b), max(a, b)
}

// divideRange maps y in [lo,hi] back through y = u*x.
func divideRange(u, lo, hi float64) (float64, float64, bool) {
	if u == 0 {
		return math.SmallestNonzeroFloat64, 8, true
	}
	a, b := lo/u, hi/u
	if a > b {
		a, b = b, a
	}
	return a, b, true
}

// fittedGain validates one complete combination against exact quantized PCM.
// Continuous propagation narrows the gain boxes first, then a bounded DFS over
// a coarse grid checks the integer constraints with incremental pruning.
func (e *fitEngine) fittedGain(variants []*variant) ([]float64, bool) {
	boxes, ok := peakBoxes(variants, e.req)
	if !ok {
		return nil, false
	}
	if !e.propagate(variants, boxes) {
		return nil, false
	}
	candidates := gainCandidates(boxes)
	state := &fitState{
		variants: variants,
		seams:    e.seams,
		samples:  make([][]int16, len(variants)),
		req:      e.req,
	}
	picked := make([]float64, len(variants))
	return walkGains(state, candidates, picked, 0)
}

func (e *fitEngine) propagate(variants []*variant, boxes []gainBox) bool {
	limit := float64(e.req.MaxSeamGap)
	const maxPasses = 64
	const eps = 1e-12
	for pass := 0; pass < maxPasses; pass++ {
		changed := false
		for _, sm := range e.seams {
			if sm.a >= len(variants) || sm.b >= len(variants) {
				continue
			}
			low, high := productRange(sm.ub, boxes[sm.b])
			low -= limit
			high += limit
			newLo, newHi, ok := divideRange(sm.ua, low, high)
			if !ok {
				return false
			}
			box := boxes[sm.a]
			width := max(box.hi-box.lo, 1e-9)
			if newLo > box.lo+eps*width {
				box.lo = newLo
				changed = true
			}
			if newHi < box.hi-eps*width {
				box.hi = newHi
				changed = true
			}
			if box.lo > box.hi+eps {
				return false
			}
			boxes[sm.a] = box
		}
		if !changed {
			return true
		}
	}
	return true
}

// gainCandidates builds a small ordered grid per variant from the propagated
// box, starting at the lower bound where the continuous optimum sits.
func gainCandidates(boxes []gainBox) [][]float64 {
	const maxPerVariant = 48
	out := make([][]float64, len(boxes))
	for i, box := range boxes {
		span := box.hi - box.lo
		step := span / float64(maxPerVariant-1)
		if min := 4.0 / 32768.0; step < min {
			step = min
		}
		seen := map[float64]bool{}
		for g := box.lo; g < box.hi && len(out[i]) < maxPerVariant; g += step {
			g = min(g, box.hi)
			if g > 0 && g <= 8 && !seen[g] {
				seen[g] = true
				out[i] = append(out[i], g)
			}
		}
		if !seen[box.hi] {
			out[i] = append(out[i], box.hi)
		}
	}
	return out
}

// fitState carries partial quantized rows for incremental integer pruning.
type fitState struct {
	variants []*variant
	seams    []seam
	samples  [][]int16
	req      PackRequest
}

func walkGains(state *fitState, candidates [][]float64, picked []float64, index int) ([]float64, bool) {
	if index == len(state.variants) {
		return append([]float64(nil), picked...), true
	}
	v := state.variants[index]
	for _, gain := range candidates[index] {
		if gain <= 0 || gain > 8+1e-9 {
			continue
		}
		row := quantizeRow(v, gain)
		if !state.peakOK(row) || !state.partialSeamsOK(index, row) {
			continue
		}
		state.samples[index] = row
		picked[index] = gain
		if gains, ok := walkGains(state, candidates, picked, index+1); ok {
			return gains, true
		}
	}
	state.samples[index] = nil
	return nil, false
}

func quantizeRow(v *variant, gain float64) []int16 {
	row := make([]int16, len(v.clip.Values))
	for k, value := range v.clip.Values {
		row[k] = toPCM(value * gain)
	}
	return row
}

func (st *fitState) peakOK(row []int16) bool {
	peak := 0
	for _, sample := range row {
		peak = max(peak, abs16(sample))
	}
	return peak >= st.req.MinPeak && peak <= st.req.MaxPeak
}

// partialSeamsOK checks every seam touching the newly fixed variant whose
// other end is already quantized, including its self-join.
func (st *fitState) partialSeamsOK(index int, row []int16) bool {
	ch := st.variants[0].clip.Format.Channels
	limit := st.req.MaxSeamGap
	for _, sm := range st.seams {
		if sm.a != index && sm.b != index {
			continue
		}
		var tail, head []int16
		if sm.a == index {
			tail = row
		} else {
			tail = st.samples[sm.a]
		}
		if sm.b == index {
			head = row
		} else {
			head = st.samples[sm.b]
		}
		if tail == nil || head == nil {
			continue
		}
		c := sm.channel
		if abs16(tail[(len(tail)-ch)+c]-head[c]) > limit {
			return false
		}
	}
	return true
}

// quantizePack applies one fixed full-channel gain per variant and returns
// the resulting integer PCM samples together with the per-variant peak.
func quantizePack(variants []*variant, gains []float64) ([][]int16, []int, bool) {
	frames := make([][]int16, len(variants))
	peaks := make([]int, len(variants))
	for i, v := range variants {
		gain := gains[i]
		if gain <= 0 || gain > 8+1e-9 {
			return nil, nil, false
		}
		row := quantizeRow(v, gain)
		peak := 0
		for _, sample := range row {
			peak = max(peak, abs16(sample))
		}
		frames[i], peaks[i] = row, peak
	}
	return frames, peaks, true
}

func abs16(v int16) int {
	if v < 0 {
		return -int(v)
	}
	return int(v)
}
