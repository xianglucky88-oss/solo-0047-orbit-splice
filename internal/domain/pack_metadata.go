package domain

import "strconv"

// PackEdit is the machine-readable manifest for a variant pack. Every WAV in
// the archive carries enough information to trace the source region and the
// exact endpoints used to build it.
type PackEdit struct {
	Schema       string        `json:"schema"`
	Format       Format        `json:"format"`
	SourceFrames int           `json:"sourceFrames"`
	Count        int           `json:"count"`
	PeakBounds   [2]int        `json:"peakBounds"`
	MaxSeamGap   int           `json:"maxSeamGap"`
	TotalScore   float64       `json:"totalScore"`
	Regions      []RegionNote  `json:"regions"`
	Variants     []VariantNote `json:"variants"`
	SeamChecks   []SeamCheck   `json:"seamChecks"`
}

// RegionNote records the input interval and search constraints per region so
// each WAV's provenance can be checked against the source recording.
type RegionNote struct {
	Index     int `json:"index"`
	Lower     int `json:"lower"`
	Upper     int `json:"upper"`
	MinPeriod int `json:"minPeriod"`
	MaxPeriod int `json:"maxPeriod"`
	Fade      int `json:"fade"`
	Context   int `json:"context"`
}

// VariantNote describes one delivered WAV.
type VariantNote struct {
	File    string         `json:"file"`
	Region  int            `json:"region"`
	Span    Range          `json:"span"`
	Period  int            `json:"periodFrames"`
	Gain    float64        `json:"gain"`
	Peak    int            `json:"peak"`
	Quality Quality        `json:"seamScore"`
	Meters  []ChannelMeter `json:"channelMeters"`
}

// SeamCheck is the measured worst-channel PCM difference between one
// variant's last frame and another variant's first frame, including itself.
type SeamCheck struct {
	From int `json:"from"`
	To   int `json:"to"`
	Gap  int `json:"gap"`
}

func describePack(source Signal, choice packChoice, req PackRequest, frames [][]int16, gaps [][]int) PackEdit {
	notes := make([]RegionNote, len(req.Regions))
	for i, spec := range req.Regions {
		notes[i] = RegionNote{
			Index: i, Lower: spec.Lower, Upper: spec.Upper,
			MinPeriod: spec.MinPeriod, MaxPeriod: spec.MaxPeriod,
			Fade: spec.Fade, Context: spec.Context,
		}
	}
	variants := make([]VariantNote, len(choice.variants))
	for i, v := range choice.variants {
		scaled := scaleSignal(v.clip, choice.gains[i])
		variants[i] = VariantNote{
			File:    variantFile(i),
			Region:  v.region,
			Span:    v.span,
			Period:  v.clip.Size,
			Gain:    choice.gains[i],
			Peak:    peakOf(frames[i]),
			Quality: v.quality,
			Meters:  levels(quantized(scaled)),
		}
	}
	checks := make([]SeamCheck, 0, len(choice.variants)*len(choice.variants))
	for i := range choice.variants {
		for j := range choice.variants {
			checks = append(checks, SeamCheck{From: i, To: j, Gap: gaps[i][j]})
		}
	}
	return PackEdit{
		Schema:       "variant-pack/v1",
		Format:       source.Format,
		SourceFrames: source.Size,
		Count:        len(choice.variants),
		PeakBounds:   [2]int{req.MinPeak, req.MaxPeak},
		MaxSeamGap:   req.MaxSeamGap,
		TotalScore:   choice.score,
		Regions:      notes,
		Variants:     variants,
		SeamChecks:   checks,
	}
}

func scaleSignal(s Signal, gain float64) Signal {
	out := Signal{Format: s.Format, Size: s.Size, Values: make([]float64, len(s.Values))}
	for i, value := range s.Values {
		out.Values[i] = value * gain
	}
	return out
}

func peakOf(samples []int16) int {
	peak := 0
	for _, sample := range samples {
		peak = max(peak, abs16(sample))
	}
	return peak
}

func variantFile(i int) string {
	return "variant-" + strconv.Itoa(i) + ".wav"
}
