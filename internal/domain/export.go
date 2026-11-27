package domain

import "encoding/json"

const Filename = "loop-master.zip"

func Build(r Request) ([]byte, error) {
	if cfg, ok := r.RingSettings(); ok {
		return BuildRing(r, cfg)
	}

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
	period := splice(source, chosen.Span, r.Fade)
	gain := normalize(period, r.TargetPeak)
	period = quantized(period)
	metadata, err := json.MarshalIndent(describe(source, period, r, chosen, gain), "", "  ")
	if err != nil {
		return nil, err
	}
	return pack(metadata, encode(period))
}
