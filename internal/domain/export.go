package domain

import "encoding/json"

const Filename = "loop-master.zip"

func Build(r Request) ([]byte, error) {
	source, err := decode(r.WAV)
	if err != nil {
		return nil, err
	}
	if err := validate(r, source); err != nil {
		return nil, err
	}
	chosen, err := selectLoop(source, r)
	if err != nil {
		return nil, err
	}
	period := splice(source, chosen.Span, r.Fade)
	if r.PeakCap != 0 {
		return buildStereo(source, period, r, chosen)
	}
	gain := normalize(period, r.TargetPeak)
	period = quantized(period)
	metadata, err := json.MarshalIndent(describe(source, period, r, chosen, gain, nil), "", "  ")
	if err != nil {
		return nil, err
	}
	return pack(metadata, encode(period))
}

// buildStereo masters the spliced period with the shared-gain,
// zero-loop-sum rounding rules and ships the product-derived quality
// control data alongside the WAV.
func buildStereo(source, period Signal, r Request, chosen Choice) ([]byte, error) {
	codes, gain, err := stereoMaster(period, r.PeakCap)
	if err != nil {
		return nil, err
	}
	out := Signal{period.Format, period.Size, make([]float64, len(codes))}
	for i, c := range codes {
		out.Values[i] = float64(c) / 32768
	}
	qc := measureStereo(codes, r.PeakCap)
	metadata, err := json.MarshalIndent(describe(source, out, r, chosen, gain, &qc), "", "  ")
	if err != nil {
		return nil, err
	}
	return pack(metadata, encode(out))
}
