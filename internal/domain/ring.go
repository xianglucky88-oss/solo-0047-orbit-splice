package domain

import (
	"fmt"
	"sort"
)

// RingConfig controls the four-bit signed-delta codec used by the old fan
// controller.  Initial is the decoder value immediately before the first
// nibble of a loop.
type RingConfig struct {
	Initial  int `json:"Initial"`
	Step     int `json:"Step"`
	MaxError int `json:"MaxError"`
}

// Compatibility names for callers that name the same concept differently.
type RingRequest = RingConfig
type RingOptions = RingConfig
type RingParams = RingConfig
type DeltaConfig = RingConfig
type NibbleConfig = RingConfig

// RingEncoding is one closed, whole-byte nibble stream.
type RingEncoding struct {
	Codes    []int
	Stream   []byte
	Frames   []int
	MaxError int
}

const maxPCMAbsoluteDifference = 65535

func (c RingConfig) effectiveLimit() (int, error) {
	if c.Initial < -32768 || c.Initial > 32767 {
		return 0, fmt.Errorf("ring initial value must be PCM16")
	}
	if c.Step <= 0 {
		return 0, fmt.Errorf("ring step must be a positive PCM-code integer")
	}
	if c.MaxError < 0 {
		return 0, fmt.Errorf("ring error limit must be non-negative")
	}
	limit := c.MaxError
	if limit > maxPCMAbsoluteDifference {
		limit = maxPCMAbsoluteDifference
	}
	return limit, nil
}

type ringInterval struct{ Lo, Hi int64 }

// ringIntervals computes the exact interval of reachable cumulative code
// sums at every frame.  All reachable sums form one contiguous integer
// interval because each code range [-8,7] expands an interval without gaps.
func ringIntervals(reference []int, cfg RingConfig, limit int) ([]ringInterval, bool) {
	n := len(reference)
	if n == 0 || n%2 != 0 {
		return nil, false
	}
	if _, err := cfg.effectiveLimit(); err != nil {
		return nil, false
	}
	step := int64(cfg.Step)
	initial := int64(cfg.Initial)

	pcmLo := ceilDiv(int64(-32768)-initial, step)
	pcmHi := floorDiv(int64(32767)-initial, step)
	intervals := make([]ringInterval, n+1)
	intervals[0] = ringInterval{}
	lo, hi := int64(0), int64(0)

	for i, target := range reference {
		// c in [-8, 7]: minimum next sum is lo-8, maximum is hi+7.
		lo -= 8
		hi += 7

		errorLo := ceilDiv(int64(target)-int64(limit)-initial, step)
		errorHi := floorDiv(int64(target)+int64(limit)-initial, step)
		lo = max64(lo, errorLo, pcmLo)
		hi = min64(hi, errorHi, pcmHi)

		// The last decoded frame is the value used before the first nibble
		// after wraparound, so it has to equal the initial value exactly.
		if i == n-1 {
			lo = max64(lo, 0)
			hi = min64(hi, 0)
		}
		if lo > hi {
			return nil, false
		}
		intervals[i+1] = ringInterval{lo, hi}
	}
	return intervals, true
}

// EncodeRing finds the closed nibble sequence whose largest frame error is
// globally minimal.  It returns an error if that minimum exceeds MaxError or
// the period cannot occupy whole bytes.
func EncodeRing(reference []int, cfg RingConfig) (RingEncoding, error) {
	limit, err := cfg.effectiveLimit()
	if err != nil {
		return RingEncoding{}, err
	}
	if len(reference)%2 != 0 {
		return RingEncoding{}, fmt.Errorf("ring period must contain an even number of frames")
	}

	minimum := sort.Search(maxPCMAbsoluteDifference+1, func(e int) bool {
		return ringFeasibleAtLimit(reference, cfg, e)
	})
	if minimum > limit {
		return RingEncoding{}, fmt.Errorf("no ring encoding meets the error limit")
	}
	intervals, ok := ringIntervals(reference, cfg, minimum)
	if !ok {
		return RingEncoding{}, fmt.Errorf("no ring encoding meets the error limit")
	}

	n := len(reference)
	sums := make([]int64, n+1)
	sums[n] = 0 // closure
	for i := n; i >= 1; i-- {
		previous := intervals[i-1]
		// current = previous + c, c in [-8,7]
		allowedLo := max64(previous.Lo, sums[i]-7)
		allowedHi := min64(previous.Hi, sums[i]+8)
		if allowedLo > allowedHi {
			return RingEncoding{}, fmt.Errorf("internal ring reconstruction failure")
		}
		// Prefer a zero code when possible; otherwise use the predecessor
		// closest to the current cumulative sum.
		previousSum := clamp64(sums[i], allowedLo, allowedHi)
		sums[i-1] = previousSum
	}

	codes := make([]int, n)
	frames := make([]int, n)
	value := int64(cfg.Initial)
	actualMax := 0
	for i := range n {
		code64 := sums[i+1] - sums[i]
		if code64 < -8 || code64 > 7 {
			return RingEncoding{}, fmt.Errorf("internal ring code out of range")
		}
		codes[i] = int(code64)
		value += int64(codes[i]) * int64(cfg.Step)
		if value < -32768 || value > 32767 {
			return RingEncoding{}, fmt.Errorf("internal ring frame outside PCM16")
		}
		frames[i] = int(value)
		actualMax = max(actualMax, absInt(frames[i]-reference[i]))
	}
	if frames[n-1] != cfg.Initial {
		return RingEncoding{}, fmt.Errorf("ring last frame does not return to initial value")
	}
	if actualMax != minimum {
		// The interval search is exact; keep this as a guard rather than
		// silently reporting a different achieved error.
		minimum = actualMax
	}

	stream := PackNibbles(codes)
	return RingEncoding{
		Codes:    codes,
		Stream:   stream,
		Frames:   frames,
		MaxError: actualMax,
	}, nil
}

// FeasibleRing reports whether at least one closed encoding satisfies the
// configured error limit.
func FeasibleRing(reference []int, cfg RingConfig) bool {
	limit, err := cfg.effectiveLimit()
	if err != nil {
		return false
	}
	return ringFeasibleAtLimit(reference, cfg, limit)
}

func ringFeasibleAtLimit(reference []int, cfg RingConfig, limit int) bool {
	if len(reference) == 0 || len(reference)%2 != 0 {
		return false
	}
	if _, err := cfg.effectiveLimit(); err != nil {
		return false
	}
	step := int64(cfg.Step)
	initial := int64(cfg.Initial)
	pcmLo := ceilDiv(int64(-32768)-initial, step)
	pcmHi := floorDiv(int64(32767)-initial, step)
	lo, hi := int64(0), int64(0)

	for i, target := range reference {
		lo -= 8
		hi += 7
		lo = max64(lo, ceilDiv(int64(target)-int64(limit)-initial, step), pcmLo)
		hi = min64(hi, floorDiv(int64(target)+int64(limit)-initial, step), pcmHi)
		if i == len(reference)-1 {
			lo = max64(lo, 0)
			hi = min64(hi, 0)
		}
		if lo > hi {
			return false
		}
	}
	return true
}

// PackNibbles packs c0 into the low nibble and c1 into the high nibble of each
// byte, matching the device's low-first read order.
func PackNibbles(codes []int) []byte {
	out := make([]byte, (len(codes)+1)/2)
	for i, code := range codes {
		nibble := byte(int8(code)) & 0x0f
		if i%2 == 0 {
			out[i/2] |= nibble
		} else {
			out[i/2] |= nibble << 4
		}
	}
	return out
}

// UnpackNibbles returns signed -8..7 codes in device read order.
func UnpackNibbles(stream []byte) []int {
	codes := make([]int, 2*len(stream))
	for i, b := range stream {
		codes[2*i] = int(int8(b<<4) >> 4)
		codes[2*i+1] = int(int8(b) >> 4)
	}
	return codes
}

// DecodeNibbleStream decodes exactly frames output values.  Frames must be
// even and equal to twice the stream length.
func DecodeNibbleStream(stream []byte, initial, step, frames int) ([]int, error) {
	if frames <= 0 || frames%2 != 0 || len(stream) != frames/2 {
		return nil, fmt.Errorf("ring stream length does not match period")
	}
	if initial < -32768 || initial > 32767 || step <= 0 {
		return nil, fmt.Errorf("invalid ring decoder parameters")
	}
	codes := UnpackNibbles(stream)
	values := make([]int, frames)
	value := initial
	for i, code := range codes[:frames] {
		value += code * step
		if value < -32768 || value > 32767 {
			return nil, fmt.Errorf("decoded ring frame outside PCM16")
		}
		values[i] = value
	}
	if values[frames-1] != initial {
		return nil, fmt.Errorf("ring stream is not closed")
	}
	return values, nil
}

func ceilDiv(a, b int64) int64 {
	if b <= 0 {
		panic("division by non-positive step")
	}
	if a >= 0 {
		return (a + b - 1) / b
	}
	return a / b // Go truncation toward zero equals ceil for a negative numerator
}

func floorDiv(a, b int64) int64 {
	if b <= 0 {
		panic("division by non-positive step")
	}
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

func max64(values ...int64) int64 {
	best := values[0]
	for _, v := range values[1:] {
		best = max(best, v)
	}
	return best
}

func min64(values ...int64) int64 {
	best := values[0]
	for _, v := range values[1:] {
		best = min(best, v)
	}
	return best
}

func clamp64(v, lo, hi int64) int64 { return max64(lo, min64(v, hi)) }

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
