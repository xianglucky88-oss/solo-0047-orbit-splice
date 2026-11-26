package domain

import (
	"encoding/json"
	"fmt"
)

const Filename = "loop-master.zip"

func Build(r Request) ([]byte, error) {
	source, err := decode(r.WAV)
	if err != nil {
		return nil, err
	}
	if err := validate(r, source.Size); err != nil {
		return nil, err
	}
	chosen, err := selectLoop(source, r)
	if err != nil {
		return nil, err
	}
	var period Signal
	gain := 1.0
	if r.Protection != nil {
		// 保护模式：用求解出的权重拼接，关闭归峰以保证受保护帧逐样精确。
		period = spliceWith(source, chosen.Span, r.Fade, chosen.Plan.weights)
		period = quantized(period)
		if err := verifyProtectedOutput(period, source, chosen.Plan, r); err != nil {
			return nil, err
		}
		if err := verifyOutputCodes(period, r); err != nil {
			return nil, err
		}
	} else {
		period = splice(source, chosen.Span, r.Fade)
		gain = normalize(period, r.TargetPeak)
		period = quantized(period)
	}
	metadata, err := json.MarshalIndent(describe(source, period, r, chosen, gain), "", "  ")
	if err != nil {
		return nil, err
	}
	return pack(metadata, encode(period))
}

// verifyOutputCodes 在量化后的成品上复核整圈相邻码值差（末接首），
// 成品相邻差可比上限多一码（PCM16 舍入所致）。
func verifyOutputCodes(out Signal, r Request) error {
	cap := r.Protection.DiffCap
	ch := out.Format.Channels
	for c := range ch {
		for i := 0; i < out.Size; i++ {
			d := out.code(i, c) - out.code((i+1)%out.Size, c)
			if d < 0 {
				d = -d
			}
			if d > cap+1 {
				return fmt.Errorf("quantized adjacent code difference %d exceeds cap %d (+1 rounding allowance) at frame %d channel %d", d, cap, i, c)
			}
		}
	}
	return nil
}
