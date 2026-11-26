package domain

import (
	"fmt"
	"math"
	"sort"
)

// snapEps is the tolerance used to treat a computed reference as an exact
// integer. References that are mathematically integral (for example a
// whole-number loop mean or a gain of one half) land within a few float64
// ulps of an integer; snapping keeps the rounding decisions exact there
// without moving any other value.
const snapEps = 1e-9

func snap(v float64) float64 {
	if r := math.Round(v); math.Abs(v-r) < snapEps {
		return r
	}
	return v
}

// StereoQC is generated from the delivered PCM code values and shipped
// next to the WAV so the receiver can audit the mono-fold behaviour.
type StereoQC struct {
	PeakCap     int     // requested integer peak limit in code units
	ChannelSums []int64 // full-loop integer sum of each channel (always zero)
	MonoMin     int     // narrowest per-frame left+right sum
	MonoMax     int     // widest per-frame left+right sum
	MonoTotal   int64   // full-loop sum of the per-frame left+right sums (always zero)
	Peak        int     // largest absolute delivered code value
}

// stereoMaster renders the spliced period to interleaved PCM code values
// under the stereo master rules. The period keeps its original origin,
// frame count and sample rate; only the sample values are reworked.
//
// Steps: work at PCM code scale, subtract each channel's full-loop mean,
// apply one gain shared by both channels (cap/maxAbs when the largest
// absolute value exceeds cap, otherwise one), then round so that every
// delivered code is the floor or ceil of its real reference, every
// channel sums to zero over the loop, and every frame's left+right sum
// (computed in wide integers) is the floor or ceil of the summed
// references — exactly equal whenever that sum is an integer.
func stereoMaster(period Signal, capLimit int) ([]int16, float64, error) {
	n := period.Size
	if period.Format.Channels != 2 {
		return nil, 0, fmt.Errorf("stereo master requires two channels")
	}
	ref := make([]float64, 2*n)
	for i, v := range period.Values {
		ref[i] = v * 32768
	}
	for c := 0; c < 2; c++ {
		var sum float64
		for i := 0; i < n; i++ {
			sum += ref[2*i+c]
		}
		mean := sum / float64(n)
		for i := 0; i < n; i++ {
			ref[2*i+c] -= mean
		}
	}
	var maxAbs float64
	for _, v := range ref {
		maxAbs = max(maxAbs, math.Abs(v))
	}
	gain := 1.0
	if maxAbs > float64(capLimit) {
		gain = float64(capLimit) / maxAbs
	}
	for i := range ref {
		ref[i] = snap(ref[i] * gain)
	}

	floorL := make([]int, n)
	floorR := make([]int, n)
	fracL := make([]float64, n)
	fracR := make([]float64, n)
	carry := make([]int, n) // floor(fracL+fracR): 0 or 1
	exact := make([]bool, n)
	var sumFloorL, sumFloorR int
	for i := 0; i < n; i++ {
		l, r := ref[2*i], ref[2*i+1]
		fl, fr := int(math.Floor(l)), int(math.Floor(r))
		floorL[i], floorR[i] = fl, fr
		fracL[i], fracR[i] = l-float64(fl), r-float64(fr)
		sumFloorL += fl
		sumFloorR += fr
		s := fracL[i] + fracR[i]
		switch {
		case math.Abs(s-1) < snapEps:
			s = 1
		case s < snapEps:
			s = 0
		}
		if s >= 1 {
			carry[i] = 1
		}
		exact[i] = s == 0 || s == 1
	}
	// Each channel's delivered codes must sum to zero over the loop, so
	// the number of ceil choices per channel is fixed by the floors.
	quotaL, quotaR := -sumFloorL, -sumFloorR

	// Frame categories: carry frames need one or two ceils across the two
	// channels, non-carry frames need zero or one. u/v mark the frames
	// where the left/right code is rounded up to the ceil.
	var nA, nA2, nBf, nBf0, nBg int
	for i := 0; i < n; i++ {
		if carry[i] == 1 {
			nA++
			if !exact[i] {
				nA2++
			}
			continue
		}
		if fracL[i] > 0 {
			nBf++
			if fracR[i] == 0 {
				nBf0++
			}
		}
		if fracR[i] > 0 {
			nBg++
		}
	}
	// y left-ceils are placed on carry frames, x = quotaL-y on the rest.
	// The bounds keep both channels' remaining ceil quotas placeable:
	// enough left-frac slots, enough right quota left for forced ceils,
	// and enough free right slots once left-ceils avoid right-frac frames.
	y := max(0, quotaL-nBf, nA-quotaR, quotaL+quotaR-nA-nBg-nBf0)
	x := quotaL - y
	if y > min(quotaL, nA) || x < 0 || x > nBf {
		return nil, 0, fmt.Errorf("cannot balance stereo rounding quotas")
	}

	upL := make([]bool, n) // left code takes the ceil
	upR := make([]bool, n) // right code takes the ceil
	aFrames := make([]int, 0, nA)
	bFrames := make([]int, 0, nBf)
	for i := 0; i < n; i++ {
		if carry[i] == 1 {
			aFrames = append(aFrames, i)
		} else if fracL[i] > 0 {
			bFrames = append(bFrames, i)
		}
	}
	// Carry frames: prefer non-exact sums (their second ceil stays free),
	// then larger left fraction, then lower index. Fully deterministic.
	sort.Slice(aFrames, func(a, b int) bool {
		i, j := aFrames[a], aFrames[b]
		if exact[i] != exact[j] {
			return !exact[i]
		}
		if fracL[i] != fracL[j] {
			return fracL[i] > fracL[j]
		}
		return i < j
	})
	for k := 0; k < y; k++ {
		upL[aFrames[k]] = true
	}
	// Non-carry frames: prefer frames with no right fraction (they cannot
	// host a right ceil anyway), then larger left fraction, then index.
	sort.Slice(bFrames, func(a, b int) bool {
		i, j := bFrames[a], bFrames[b]
		if zi, zj := fracR[i] == 0, fracR[j] == 0; zi != zj {
			return zi
		}
		if fracL[i] != fracL[j] {
			return fracL[i] > fracL[j]
		}
		return i < j
	})
	for k := 0; k < x; k++ {
		upL[bFrames[k]] = true
	}

	// Right channel: carry frames without a left ceil are forced up.
	for i := 0; i < n; i++ {
		if carry[i] == 1 && !upL[i] {
			upR[i] = true
		}
	}
	// The remaining quota z goes to free slots: non-exact carry frames
	// that took a left ceil, and non-carry frames with a right fraction.
	free := make([]int, 0, n)
	for i := 0; i < n; i++ {
		switch {
		case carry[i] == 1 && upL[i] && !exact[i]:
			free = append(free, i)
		case carry[i] == 0 && !upL[i] && fracR[i] > 0:
			free = append(free, i)
		}
	}
	sort.Slice(free, func(a, b int) bool {
		i, j := free[a], free[b]
		if fracR[i] != fracR[j] {
			return fracR[i] > fracR[j]
		}
		return i < j
	})
	z := quotaR - (nA - y)
	if z < 0 || z > len(free) {
		return nil, 0, fmt.Errorf("cannot balance stereo rounding quotas")
	}
	for k := 0; k < z; k++ {
		upR[free[k]] = true
	}

	pairL := make([]int, n)
	pairR := make([]int, n)
	for i := 0; i < n; i++ {
		pairL[i], pairR[i] = floorL[i], floorR[i]
		if upL[i] {
			pairL[i]++
		}
		if upR[i] {
			pairR[i]++
		}
	}
	if err := checkStereo(pairL, pairR, floorL, floorR, fracL, fracR, carry, exact, capLimit); err != nil {
		return nil, 0, err
	}
	codes := make([]int16, 2*n)
	for i := 0; i < n; i++ {
		codes[2*i] = int16(pairL[i])
		codes[2*i+1] = int16(pairR[i])
	}
	return codes, gain, nil
}

// checkStereo re-verifies every delivered code against the mastering
// rules before the artifact is allowed out.
func checkStereo(pairL, pairR, floorL, floorR []int, fracL, fracR []float64, carry []int, exact []bool, capLimit int) error {
	n := len(pairL)
	var sumL, sumR int64
	for i := 0; i < n; i++ {
		l, r := pairL[i], pairR[i]
		if l < -capLimit || l > capLimit || r < -capLimit || r > capLimit {
			return fmt.Errorf("delivered code exceeds the peak cap")
		}
		if l != floorL[i] && l != floorL[i]+1 {
			return fmt.Errorf("left code is not a floor/ceil of its reference")
		}
		if r != floorR[i] && r != floorR[i]+1 {
			return fmt.Errorf("right code is not a floor/ceil of its reference")
		}
		if l == floorL[i]+1 && fracL[i] == 0 {
			return fmt.Errorf("left code overshoots an integral reference")
		}
		if r == floorR[i]+1 && fracR[i] == 0 {
			return fmt.Errorf("right code overshoots an integral reference")
		}
		uv := (l - floorL[i]) + (r - floorR[i])
		lo, hi := carry[i], carry[i]+1
		if exact[i] {
			hi = carry[i]
		}
		if uv < lo || uv > hi {
			return fmt.Errorf("frame sum is not a floor/ceil of the reference sum")
		}
		sumL += int64(l)
		sumR += int64(r)
	}
	if sumL != 0 || sumR != 0 {
		return fmt.Errorf("channel loop sums are not zero")
	}
	return nil
}

// measureStereo derives the quality-control figures from the delivered
// PCM code values, using wide accumulators for the per-frame sums.
func measureStereo(codes []int16, capLimit int) StereoQC {
	n := len(codes) / 2
	qc := StereoQC{PeakCap: capLimit, ChannelSums: []int64{0, 0}}
	for i := 0; i < n; i++ {
		l, r := int(codes[2*i]), int(codes[2*i+1])
		qc.ChannelSums[0] += int64(l)
		qc.ChannelSums[1] += int64(r)
		m := l + r // wide enough: |l|,|r| <= 32767
		if i == 0 || m < qc.MonoMin {
			qc.MonoMin = m
		}
		if i == 0 || m > qc.MonoMax {
			qc.MonoMax = m
		}
		qc.MonoTotal += int64(m)
		if a := max(abs(l), abs(r)); a > qc.Peak {
			qc.Peak = a
		}
	}
	return qc
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
