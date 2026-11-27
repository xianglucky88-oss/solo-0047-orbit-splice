package domain

import (
	"encoding/json"
	"fmt"
)

// Layer is one independent ambient sound layer. It carries the same per-layer
// seam search parameters as a single Request plus a zero-based sync Marker
// pointing at a source frame.
type Layer struct {
	WAV                  []byte
	Start, End           Window
	MinPeriod, MaxPeriod int
	Fade, Context        int
	Marker               int

	// TargetPeak is accepted for request-shape compatibility but layered
	// builds always preserve the original level (unity gain).
	TargetPeak float64

	// Alternative field names for Go callers. Canonical fields win when set.
	SyncMarker             int
	Mark                   int
	Overlap, OverlapFrames int
	Crossfade              int
	CompareWindow          int
	StartWindow, EndWindow Window
	StartRange, EndRange   Window
}

// Bundle asks for two or three equal-length layers mixed under one Margin.
type Bundle struct {
	Layers []Layer
	// Margin is the symmetric pre-clipping sum bound in signed PCM units
	// (0..32767). A zero value means "sum must be exactly zero".
	Margin int

	// Alternative names for Margin used by some callers.
	Headroom, MaxSum, SumLimit, Ceiling int
	Limit                               int
}

// normalizeAliases folds alternative Go field names into canonical fields.
// It is a no-op for HTTP-decoded requests, which already map aliases.
func (b *Bundle) normalizeAliases() {
	if b.Margin == 0 {
		for _, v := range []int{b.Headroom, b.MaxSum, b.SumLimit, b.Ceiling, b.Limit} {
			if v != 0 {
				b.Margin = v
				break
			}
		}
	}
	for i := range b.Layers {
		l := &b.Layers[i]
		if l.Marker == 0 {
			switch {
			case l.SyncMarker != 0:
				l.Marker = l.SyncMarker
			case l.Mark != 0:
				l.Marker = l.Mark
			}
		}
		if l.Fade == 0 {
			for _, v := range []int{l.Overlap, l.OverlapFrames, l.Crossfade} {
				if v != 0 {
					l.Fade = v
					break
				}
			}
		}
		if l.Context == 0 && l.CompareWindow != 0 {
			l.Context = l.CompareWindow
		}
		if l.Start == (Window{}) {
			switch {
			case l.StartWindow != (Window{}):
				l.Start = l.StartWindow
			case l.StartRange != (Window{}):
				l.Start = l.StartRange
			}
		}
		if l.End == (Window{}) {
			switch {
			case l.EndWindow != (Window{}):
				l.End = l.EndWindow
			case l.EndRange != (Window{}):
				l.End = l.EndRange
			}
		}
	}
}

// Request aliases kept for callers that name the multi-layer document a
// "multi request" or "bundle request".
type (
	MultiRequest      = Bundle
	BundleRequest     = Bundle
	LayeredRequest    = Bundle
	MultiLayerRequest = Bundle
	MixRequest        = Bundle
	LayerRequest      = Layer
	LayerSpec         = Layer
	Track             = Layer
	Stem              = Layer
)

// layerCandidate is one seam candidate for one layer together with the
// marker-rotated finished PCM vectors.
type layerCandidate struct {
	choice Choice
	shift  int
	pcm    []int16
}

// LayerReport records the provenance of a delivered layer inside a bundle.
type LayerReport struct {
	Index        int
	File         string
	Marker       int
	SourceFrames int
	OriginFrame  int
	ShiftFrames  int
	PeriodFrames int

	// Start/End are the selected source endpoints [Start, End).
	Start int
	End   int

	StartWindow Window
	EndWindow   Window
	MinPeriod   int
	MaxPeriod   int
	FadeFrames  int
	Context     int

	// Selected mirrors the single-layer selection document; the embedded
	// Choice also promotes Span/Quality/Evaluated directly.
	Selected Choice
	Choice
}

// BundleReport is the edit.json payload of a multi-layer archive.
type BundleReport struct {
	Schema       string
	Mode         string
	Format       Format
	CommonFrames int
	PeriodFrames int
	Margin       int

	// Convenience summaries parallel to Layers.
	Files   []string
	Markers []int
	Spans   []Range

	MixPeak         int
	MixPeakFrame    int
	MixPeakChannel  int
	MixChannelPeaks []int

	Periods               []int
	EvaluatedCombinations int

	Layers []LayerReport
	// Tracks/LayerResults are aliases of Layers for consumers using those names.
	Tracks       []LayerReport
	LayerResults []LayerReport
}

// BuildLayers is an explicitly named alias of BuildBundle.
func BuildLayers(b Bundle) ([]byte, error) { return BuildBundle(b) }

// BuildMulti is another natural name for the same entry point.
func BuildMulti(b MultiRequest) ([]byte, error) { return BuildBundle(b) }

// BuildLayered/BuildMultiLayer are further entry-point name aliases.
func BuildLayered(b LayeredRequest) ([]byte, error) { return BuildBundle(b) }

func BuildMultiLayer(b MultiLayerRequest) ([]byte, error) { return BuildBundle(b) }

// AnalyzeBundle returns the structured report and per-layer WAV bytes without
// packing the ZIP, for callers that want the selection details directly.
func AnalyzeBundle(b Bundle) (BundleReport, [][]byte, error) { return composeBundle(b) }

// BuildBundle constructs the multi-layer archive.
func BuildBundle(b Bundle) ([]byte, error) {
	b.normalizeAliases()
	report, waves, err := composeBundle(b)
	if err != nil {
		return nil, err
	}
	meta, err := marshalBundle(report)
	if err != nil {
		return nil, err
	}
	files := []packedFile{{"edit.json", meta}}
	for i, w := range waves {
		files = append(files, packedFile{fmt.Sprintf("layer-%d.wav", i), w})
	}
	return packFiles(files)
}

// composeBundle runs every validation, selection, mix check and WAV encode.
func composeBundle(b Bundle) (BundleReport, [][]byte, error) {
	if len(b.Layers) < 2 || len(b.Layers) > 3 {
		return BundleReport{}, nil, fmt.Errorf("layered build requires exactly 2 or 3 layers, got %d", len(b.Layers))
	}
	if b.Margin < 0 || b.Margin > 32767 {
		return BundleReport{}, nil, fmt.Errorf("margin must be within 0..32767 signed PCM units, got %d", b.Margin)
	}

	sources := make([]Signal, len(b.Layers))
	for i, l := range b.Layers {
		s, err := decode(l.WAV)
		if err != nil {
			return BundleReport{}, nil, fmt.Errorf("layer %d WAV: %w", i, err)
		}
		sources[i] = s
	}
	format := sources[0].Format
	for i := 1; i < len(sources); i++ {
		if sources[i].Format != format {
			return BundleReport{}, nil, fmt.Errorf(
				"all layers must share sample rate and channels: layer 0 is %d Hz/%d ch, layer %d is %d Hz/%d ch",
				format.Rate, format.Channels, i, sources[i].Format.Rate, sources[i].Format.Channels)
		}
	}

	reqs := make([]Request, len(b.Layers))
	for i, l := range b.Layers {
		r := Request{
			Start: l.Start, End: l.End,
			MinPeriod: l.MinPeriod, MaxPeriod: l.MaxPeriod,
			Fade: l.Fade, Context: l.Context,
			TargetPeak: 0, // layered deliveries keep unity gain
		}
		if err := validate(r, sources[i].Size); err != nil {
			return BundleReport{}, nil, fmt.Errorf("layer %d: %w", i, err)
		}
		if l.Marker < 0 || l.Marker >= sources[i].Size {
			return BundleReport{}, nil, fmt.Errorf(
				"layer %d marker %d is not a legal zero-based source frame (source has %d frames, valid 0..%d)",
				i, l.Marker, sources[i].Size, sources[i].Size-1)
		}
		reqs[i] = r
	}

	// feasible[i][period] = marker-safe candidates for layer i.
	feasible := make([]map[int][]*layerCandidate, len(b.Layers))
	baseCounts := make([]int, len(b.Layers))
	overlapRejected := make([]int, len(b.Layers))
	for i := range b.Layers {
		list, base, rejected, err := enumerateLayer(sources[i], reqs[i], b.Layers[i].Marker)
		if err != nil {
			return BundleReport{}, nil, fmt.Errorf("layer %d: %w", i, err)
		}
		baseCounts[i] = base
		overlapRejected[i] = rejected
		feasible[i] = list
	}

	// Intersect period sets: every layer must offer at least one marker-safe
	// candidate at the same period length.
	common := map[int]bool{}
	for p := range feasible[0] {
		common[p] = true
	}
	for i := 1; i < len(feasible); i++ {
		for p := range common {
			if len(feasible[i][p]) == 0 {
				delete(common, p)
			}
		}
	}
	if len(common) == 0 {
		return BundleReport{}, nil, fmt.Errorf("%s", noCommonPeriodReason(b, sources, feasible, baseCounts, overlapRejected))
	}

	periods := make([]int, 0, len(common))
	for p := range common {
		periods = append(periods, p)
	}
	sortInts(periods)

	var best []assigned
	var bestScore float64
	var bestPeak int
	var bestPeakFrame, bestPeakCh int
	var bestChPeaks []int
	evaluated, qualified := 0, 0
	found := false
	lowestRejectedPeak := -1

	for _, p := range periods {
		lists := make([][]*layerCandidate, len(b.Layers))
		for i := range b.Layers {
			lists[i] = feasible[i][p]
		}
		eachCombo(lists, func(combo []*layerCandidate) bool {
			evaluated++
			total := 0.0
			for _, c := range combo {
				total += c.choice.Quality.Score
			}
			if found && total > bestScore {
				return true // cannot improve score; skip the mix scan
			}
			peak, pf, pc, chPeaks := mixPeak(combo, format.Channels)
			if peak > b.Margin {
				if lowestRejectedPeak < 0 || peak < lowestRejectedPeak {
					lowestRejectedPeak = peak
				}
				return true
			}
			qualified++
			if !found || total < bestScore || (total == bestScore && comboEarlier(combo, best)) {
				found = true
				bestScore = total
				best = make([]assigned, len(b.Layers))
				for i, c := range combo {
					best[i] = assigned{i, c}
				}
				bestPeak = peak
				bestPeakFrame = pf
				bestPeakCh = pc
				bestChPeaks = chPeaks
			}
			return true
		})
	}

	if !found {
		return BundleReport{}, nil, fmt.Errorf(
			"no layer combination stays inside margin %d: evaluated %d equal-length combination(s), %d qualified; smallest pre-clipping sum peak was %d",
			b.Margin, evaluated, qualified, lowestRejectedPeak)
	}

	frames := best[0].cand.choice.Span.Frames
	waves := make([][]byte, len(b.Layers))
	reports := make([]LayerReport, len(b.Layers))
	files := make([]string, len(b.Layers))
	markers := make([]int, len(b.Layers))
	spans := make([]Range, len(b.Layers))
	for i, a := range best {
		c := a.cand
		waves[i] = encodePCM16(format, c.pcm)
		l := b.Layers[i]
		name := fmt.Sprintf("layer-%d.wav", i)
		reports[i] = LayerReport{
			Index: i, File: name,
			Marker: l.Marker, SourceFrames: sources[i].Size,
			OriginFrame: c.choice.Span.Start + l.Fade,
			ShiftFrames: c.shift, PeriodFrames: frames,
			Start: c.choice.Span.Start, End: c.choice.Span.End,
			StartWindow: l.Start, EndWindow: l.End,
			MinPeriod: l.MinPeriod, MaxPeriod: l.MaxPeriod,
			FadeFrames: l.Fade, Context: l.Context,
			Selected: c.choice, Choice: c.choice,
		}
		files[i] = name
		markers[i] = l.Marker
		spans[i] = c.choice.Span
	}

	report := BundleReport{
		Schema: "loop-master/v1", Mode: "layers", Format: format,
		CommonFrames: frames, PeriodFrames: frames, Margin: b.Margin,
		Files: files, Markers: markers, Spans: spans,
		MixPeak: bestPeak, MixPeakFrame: bestPeakFrame, MixPeakChannel: bestPeakCh,
		MixChannelPeaks:       bestChPeaks,
		Periods:               periods,
		EvaluatedCombinations: evaluated,
		Layers:                reports, Tracks: reports, LayerResults: reports,
	}
	return report, waves, nil
}

// enumerateLayer reproduces selectLoop's candidate/score behaviour and adds
// the marker overlap-source rule plus marker rotation PCM.
func enumerateLayer(s Signal, r Request, marker int) (map[int][]*layerCandidate, int, int, error) {
	out := map[int][]*layerCandidate{}
	base, rejected := 0, 0
	for a := r.Start.First; a <= r.Start.Last; a++ {
		for e := r.End.First; e <= r.End.Last; e++ {
			span, ok := candidate(a, e, r)
			if !ok {
				continue
			}
			base++
			if markerInOverlapSource(marker, span, r.Fade) {
				rejected++
				continue
			}
			q := evaluate(s, span, r)
			period := splice(s, span, r.Fade)
			period = quantized(period) // unity gain: preserve original level
			origin := span.Start + r.Fade
			shift := modInt(marker-origin, span.Frames)
			raw := make([]int16, len(period.Values))
			for i, v := range period.Values {
				raw[i] = toPCM(v)
			}
			pcm := rotatePCM(raw, span.Frames, s.Format.Channels, shift)
			c := &layerCandidate{
				choice: Choice{Span: span, Quality: q, Evaluated: base},
				shift:  shift,
				pcm:    pcm,
			}
			out[span.Frames] = append(out[span.Frames], c)
		}
	}
	if base == 0 {
		return nil, 0, 0, fmt.Errorf("no candidate fits the requested period and context")
	}
	return out, base, rejected, nil
}

// markerInOverlapSource reports whether marker is inside either source region
// feeding the crossfade: head [Start, Start+Fade) or tail [End-Fade, End).
// Membership is intentional even when a blend endpoint has zero weight on the
// marker's side.
func markerInOverlapSource(marker int, span Range, fade int) bool {
	if fade <= 0 {
		return false
	}
	if marker >= span.Start && marker < span.Start+fade {
		return true
	}
	if marker >= span.End-fade && marker < span.End {
		return true
	}
	return false
}

// rotatePCM left-rotates interleaved frame-wise PCM by shift frames.
func rotatePCM(pcm []int16, frames, channels, shift int) []int16 {
	if shift == 0 || frames <= 1 {
		return pcm
	}
	out := make([]int16, len(pcm))
	for f := 0; f < frames; f++ {
		src := (f + shift) % frames
		copy(out[f*channels:(f+1)*channels], pcm[src*channels:(src+1)*channels])
	}
	return out
}

// mixPeak sums finished signed PCM values at unit gain and returns the worst
// absolute pre-clipping sum plus its location and per-channel peaks.
func mixPeak(combo []*layerCandidate, channels int) (peak, frame, channel int, channelPeaks []int) {
	frames := len(combo[0].pcm) / channels
	channelPeaks = make([]int, channels)
	for f := 0; f < frames; f++ {
		for c := 0; c < channels; c++ {
			sum := 0
			idx := f*channels + c
			for _, lc := range combo {
				sum += int(lc.pcm[idx])
			}
			a := absInt(sum)
			if a > channelPeaks[c] {
				channelPeaks[c] = a
			}
			if a > peak {
				peak, frame, channel = a, f, c
			}
		}
	}
	return peak, frame, channel, channelPeaks
}

// comboEarlier lexicographically compares (layer0 start,end, layer1 ...).
func comboEarlier(combo []*layerCandidate, best []assigned) bool {
	for i := range combo {
		x, y := combo[i].choice.Span, best[i].cand.choice.Span
		if x.Start != y.Start {
			return x.Start < y.Start
		}
		if x.End != y.End {
			return x.End < y.End
		}
	}
	return false
}

type assigned struct {
	layer int
	cand  *layerCandidate
}

// eachCombo enumerates the Cartesian product of per-layer candidate lists.
// Lists are already in submission (start asc, then end asc) order. Returning
// false from visit stops enumeration.
func eachCombo(lists [][]*layerCandidate, visit func([]*layerCandidate) bool) {
	k := len(lists)
	idx := make([]int, k)
	combo := make([]*layerCandidate, k)
	for {
		for i := range k {
			combo[i] = lists[i][idx[i]]
		}
		if !visit(combo) {
			return
		}
		// Advance with the last layer as the innermost digit.
		d := k - 1
		for d >= 0 {
			idx[d]++
			if idx[d] < len(lists[d]) {
				break
			}
			idx[d] = 0
			d--
		}
		if d < 0 {
			return
		}
	}
}

func noCommonPeriodReason(b Bundle, sources []Signal, feasible []map[int][]*layerCandidate, base, rejected []int) string {
	msg := "no common period exists across all layers"
	for i := range b.Layers {
		if base[i] == 0 {
			msg += fmt.Sprintf("; layer %d has no seam-valid candidate", i)
			continue
		}
		if len(feasible[i]) == 0 {
			msg += fmt.Sprintf("; layer %d has %d seam candidate(s) but all %d were rejected because marker %d lies in an overlap source region",
				i, base[i], rejected[i], b.Layers[i].Marker)
			continue
		}
		ps := make([]int, 0, len(feasible[i]))
		for p := range feasible[i] {
			ps = append(ps, p)
		}
		sortInts(ps)
		msg += fmt.Sprintf("; layer %d (source frames %d, marker %d, %d overlap-rejected) offers periods %v",
			i, sources[i].Size, b.Layers[i].Marker, rejected[i], ps)
	}
	return msg
}

func modInt(x, n int) int {
	r := x % n
	if r < 0 {
		r += n
	}
	return r
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func sortInts(xs []int) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && xs[j-1] > xs[j]; j-- {
			xs[j-1], xs[j] = xs[j], xs[j-1]
		}
	}
}

// marshalBundle indents the report like the single-layer edit.json.
func marshalBundle(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
