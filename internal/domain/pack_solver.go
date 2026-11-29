package domain

import "math"

// variant is one spliced loop before gain and quantization, still tied to the
// region and candidate it came from.
type variant struct {
	region    int
	span      Range
	quality   Quality
	clip      Signal
	floatPeak float64
}

// gainBox is the feasible open/closed interval for one variant's fixed
// full-channel gain after the peak envelope is applied.
type gainBox struct {
	lo, hi float64
}

// peakBoxes derives lo <= 32768*peak*gain <= hi in integer PCM units. Rounding
// half-integers are absorbed by testing the exact quantized result afterwards.
func peakBoxes(variants []*variant, req PackRequest) ([]gainBox, bool) {
	boxes := make([]gainBox, len(variants))
	for i, v := range variants {
		if v.floatPeak <= 0 {
			return nil, false
		}
		lo := (float64(req.MinPeak) - 0.5) / (32768 * v.floatPeak)
		hi := (float64(req.MaxPeak) + 0.5) / (32768 * v.floatPeak)
		lo = max(lo, math.SmallestNonzeroFloat64)
		hi = min(hi, 8.0)
		if lo > hi {
			return nil, false
		}
		boxes[i] = gainBox{lo: lo, hi: hi}
	}
	return boxes, true
}
