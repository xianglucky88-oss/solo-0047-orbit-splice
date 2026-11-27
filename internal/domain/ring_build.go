package domain

import (
	"encoding/json"
	"fmt"
	"sort"
)

// RingResult is the fully assembled ring artifact.
type RingResult struct {
	Metadata []byte
	Stream   []byte
}

type ringSelection struct {
	Choice
}

// RingSettings resolves the canonical and compatibility request fields.
func (r Request) RingSettings() (RingConfig, bool) {
	nested := []any{r.Ring, r.RingStream, r.Delta, r.DeltaStream, r.Nibble, r.NibbleStream, r.Codec, r.Encoding}
	var cfg RingConfig
	nestedPresent := false
	for _, value := range nested {
		parsed, present := ringConfigFromValue(value)
		if !present {
			continue
		}
		nestedPresent = true
		if cfg.Initial == 0 {
			cfg.Initial = parsed.Initial
		}
		if cfg.Step == 0 {
			cfg.Step = parsed.Step
		}
		if cfg.MaxError == 0 {
			cfg.MaxError = parsed.MaxError
		}
	}

	flatPresent := r.Step != 0 || r.StepSize != 0 || r.StepValue != 0 || r.DeltaStep != 0 ||
		r.CodeStep != 0 || r.PCMStep != 0 || r.Stride != 0 || r.Increment != 0 || r.Quantum != 0 ||
		r.MaxError != 0 || r.ErrorLimit != 0 || r.ErrorTolerance != 0 || r.Tolerance != 0 ||
		r.MaxAbsoluteError != 0 || r.ErrorBound != 0 || r.ErrorCap != 0 || r.AllowedError != 0 ||
		r.FrameErrorLimit != 0 || r.MaxFrameError != 0 || r.MaximumError != 0

	if cfg.Initial == 0 {
		cfg.Initial = firstNonZeroInt(r.InitialValue, r.Initial, r.InitialPCM, r.InitialPCM16,
			r.Init, r.Seed, r.SeedValue)
	}
	if cfg.Step == 0 {
		cfg.Step = firstNonZeroInt(r.Step, r.StepSize, r.StepValue, r.DeltaStep, r.CodeStep,
			r.PCMStep, r.Stride, r.Increment, r.Quantum)
	}
	if cfg.MaxError == 0 {
		cfg.MaxError = firstNonZeroInt(r.MaxError, r.ErrorLimit, r.ErrorTolerance, r.Tolerance,
			r.MaxAbsoluteError, r.ErrorBound, r.ErrorCap, r.AllowedError, r.FrameErrorLimit,
			r.MaxFrameError, r.MaximumError)
	}
	return cfg, nestedPresent || flatPresent
}

func firstNonZeroInt(values ...int) int {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

func ringConfigFromValue(value any) (RingConfig, bool) {
	if value == nil {
		return RingConfig{}, false
	}
	switch v := value.(type) {
	case *RingConfig:
		if v == nil {
			return RingConfig{}, false
		}
		return *v, true
	case RingConfig:
		return v, true
	}

	data, err := json.Marshal(value)
	if err != nil {
		return RingConfig{}, false
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return RingConfig{}, false
	}
	values := make(map[string]json.RawMessage)
	for key, item := range raw {
		if kind := ringScalarKind(normalizeJSONKey(key)); kind != "" {
			values[kind] = item
		}
	}
	if len(values) == 0 {
		return RingConfig{}, false
	}
	cfg, err := ringConfigFromRaw(values)
	if err != nil {
		return RingConfig{}, false
	}
	return cfg, true
}

func BuildRing(r Request, cfg RingConfig) ([]byte, error) {
	source, err := decode(r.WAV)
	if err != nil {
		return nil, err
	}
	if err := validate(r, source.Size); err != nil {
		return nil, err
	}
	if source.Format.Channels != 1 {
		return nil, fmt.Errorf("ring streams require a mono PCM16 source")
	}
	if _, err := cfg.effectiveLimit(); err != nil {
		return nil, err
	}

	chosen, reference, err := selectRing(source, r, cfg)
	if err != nil {
		return nil, err
	}
	encoding, err := EncodeRing(reference, cfg)
	if err != nil {
		return nil, err
	}

	meta, err := describeRing(source, reference, r, chosen, cfg, encoding)
	if err != nil {
		return nil, err
	}
	return packRing(meta, encoding.Stream)
}

func selectRing(s Signal, r Request, cfg RingConfig) (Choice, []int, error) {
	type scoredCandidate struct {
		span    Range
		quality Quality
		start   int
		end     int
	}

	evaluated := 0
	candidates := make([]scoredCandidate, 0)
	for a := r.Start.First; a <= r.Start.Last; a++ {
		for b := r.End.First; b <= r.End.Last; b++ {
			p, ok := candidate(a, b, r)
			if !ok {
				continue
			}
			evaluated++
			candidates = append(candidates, scoredCandidate{
				span:    p,
				quality: evaluate(s, p, r),
				start:   a,
				end:     b,
			})
		}
	}

	// Rank by the unchanged seam score first.  Endpoint order is only the
	// tie-break: earliest start, then earliest end.  Testing in this order
	// also avoids frame work for lower-ranked seams once a valid one exists.
	sort.SliceStable(candidates, func(i, j int) bool {
		x, y := candidates[i], candidates[j]
		if x.quality.Score != y.quality.Score {
			return x.quality.Score < y.quality.Score
		}
		if x.start != y.start {
			return x.start < y.start
		}
		return x.end < y.end
	})

	for _, candidate := range candidates {
		p := candidate.span
		if p.Frames%2 != 0 {
			continue
		}
		reference := ringReference(s, p, r.Fade)
		if !FeasibleRing(reference, cfg) {
			continue
		}
		return Choice{
			Span:      p,
			Quality:   candidate.quality,
			Evaluated: evaluated,
		}, reference, nil
	}

	return Choice{}, nil, fmt.Errorf("no ring seam satisfies the frame error limit")
}

func ringReference(s Signal, p Range, fade int) []int {
	output := quantized(splice(s, p, fade))
	reference := make([]int, output.Size)
	for i, v := range output.Values {
		reference[i] = int(toPCM(v))
	}
	return reference
}

type RingMetadata struct {
	Edit
	Delivery            string      `json:"Delivery"`
	Codec               string      `json:"Codec"`
	NibbleOrder         string      `json:"NibbleOrder"`
	CodeRange           [2]int      `json:"CodeRange"`
	FramesPerByte       int         `json:"FramesPerByte"`
	ClosedLoop          bool        `json:"ClosedLoop"`
	StreamFile          string      `json:"StreamFile"`
	FileName            string      `json:"FileName"`
	Filename            string      `json:"Filename"`
	FilePath            string      `json:"FilePath"`
	Stream              []byte      `json:"Stream,omitempty"`
	CodeStream          []byte      `json:"CodeStream,omitempty"`
	RingStream          []byte      `json:"RingStream,omitempty"`
	NibbleStream        []byte      `json:"NibbleStream,omitempty"`
	DeltaStream         []byte      `json:"DeltaStream,omitempty"`
	StreamBytes         []int       `json:"StreamBytes"`
	Bytes               []int       `json:"Bytes"`
	Codes               []int       `json:"Codes"`
	Nibbles             []int       `json:"Nibbles"`
	Frames              []int       `json:"Frames"`
	DecodedFrames       []int       `json:"DecodedFrames"`
	Initial             int         `json:"Initial"`
	InitialValue        int         `json:"InitialValue"`
	InitialPCM          int         `json:"InitialPCM"`
	InitialPCM16        int         `json:"InitialPCM16"`
	Step                int         `json:"Step"`
	StepSize            int         `json:"StepSize"`
	MaxError            int         `json:"MaxError"`
	ErrorLimit          int         `json:"ErrorLimit"`
	ErrorTolerance      int         `json:"ErrorTolerance"`
	AchievedMaxError    int         `json:"AchievedMaxError"`
	ActualMaxError      int         `json:"ActualMaxError"`
	MinMaxError         int         `json:"MinMaxError"`
	BestMaxError        int         `json:"BestMaxError"`
	MinimumMaxError     int         `json:"MinimumMaxError"`
	MinimalMaxError     int         `json:"MinimalMaxError"`
	MaxAbsError         int         `json:"MaxAbsError"`
	MaxAbsoluteError    int         `json:"MaxAbsoluteError"`
	PeriodBytes         int         `json:"PeriodBytes"`
	ByteCount           int         `json:"ByteCount"`
	ByteLength          int         `json:"ByteLength"`
	StreamLength        int         `json:"StreamLength"`
	PeriodLength        int         `json:"PeriodLength"`
	LoopLength          int         `json:"LoopLength"`
	FrameCount          int         `json:"FrameCount"`
	SampleRate          int         `json:"SampleRate"`
	SampleRateSnake     int         `json:"sample_rate"`
	Rate                int         `json:"Rate"`
	PeriodFramesSnake   int         `json:"period_frames"`
	PeriodBytesSnake    int         `json:"period_bytes"`
	SourceStartSnake    int         `json:"source_start"`
	SourceEndSnake      int         `json:"source_end"`
	SourceIntervalSnake [2]int      `json:"source_interval"`
	StreamFileSnake     string      `json:"stream_file"`
	ActualMaxErrorSnake int         `json:"actual_max_absolute_error"`
	SourceStart         int         `json:"SourceStart"`
	SourceEnd           int         `json:"SourceEnd"`
	Start               int         `json:"Start"`
	End                 int         `json:"End"`
	SourceInterval      [2]int      `json:"SourceInterval"`
	SourceRange         Range       `json:"SourceRange"`
	Source              Range       `json:"Source"`
	Ring                RingSummary `json:"Ring"`
	Decoder             RingSummary `json:"Decoder"`
	DecodeParams        RingSummary `json:"DecodeParams"`
	Parameters          RingSummary `json:"Parameters"`
}

type RingSummary struct {
	Delivery         string `json:"Delivery"`
	Codec            string `json:"Codec"`
	StreamFile       string `json:"StreamFile"`
	Initial          int    `json:"Initial"`
	InitialValue     int    `json:"InitialValue"`
	Step             int    `json:"Step"`
	StepSize         int    `json:"StepSize"`
	MaxError         int    `json:"MaxError"`
	ErrorLimit       int    `json:"ErrorLimit"`
	AchievedMaxError int    `json:"AchievedMaxError"`
	ActualMaxError   int    `json:"ActualMaxError"`
	PeriodFrames     int    `json:"PeriodFrames"`
	PeriodBytes      int    `json:"PeriodBytes"`
	SourceStart      int    `json:"SourceStart"`
	SourceEnd        int    `json:"SourceEnd"`
	NibbleOrder      string `json:"NibbleOrder"`
	FramesPerByte    int    `json:"FramesPerByte"`
}

func describeRing(source Signal, reference []int, r Request, chosen Choice, cfg RingConfig, encoded RingEncoding) ([]byte, error) {
	refSignal := splice(source, chosen.Span, r.Fade)
	base := describe(source, quantized(refSignal), r, chosen, 1)
	start, end := chosen.Span.Start, chosen.Span.End
	streamBytes := make([]int, len(encoded.Stream))
	for i, b := range encoded.Stream {
		streamBytes[i] = int(b)
	}
	summary := RingSummary{
		Delivery:         "nibble-delta-ring",
		Codec:            "signed-4bit-pcm-delta",
		StreamFile:       "stream.bin",
		Initial:          cfg.Initial,
		InitialValue:     cfg.Initial,
		Step:             cfg.Step,
		StepSize:         cfg.Step,
		MaxError:         cfg.MaxError,
		ErrorLimit:       cfg.MaxError,
		AchievedMaxError: encoded.MaxError,
		ActualMaxError:   encoded.MaxError,
		PeriodFrames:     chosen.Span.Frames,
		PeriodBytes:      len(encoded.Stream),
		SourceStart:      start,
		SourceEnd:        end,
		NibbleOrder:      "low-four-bits-first",
		FramesPerByte:    2,
	}
	meta := RingMetadata{
		Edit:                base,
		Delivery:            summary.Delivery,
		Codec:               summary.Codec,
		NibbleOrder:         summary.NibbleOrder,
		CodeRange:           [2]int{-8, 7},
		FramesPerByte:       2,
		ClosedLoop:          true,
		StreamFile:          summary.StreamFile,
		FileName:            summary.StreamFile,
		Filename:            summary.StreamFile,
		FilePath:            summary.StreamFile,
		Stream:              encoded.Stream,
		CodeStream:          encoded.Stream,
		RingStream:          encoded.Stream,
		NibbleStream:        encoded.Stream,
		DeltaStream:         encoded.Stream,
		StreamBytes:         streamBytes,
		Bytes:               streamBytes,
		Codes:               encoded.Codes,
		Nibbles:             encoded.Codes,
		Frames:              encoded.Frames,
		DecodedFrames:       encoded.Frames,
		Initial:             cfg.Initial,
		InitialValue:        cfg.Initial,
		InitialPCM:          cfg.Initial,
		InitialPCM16:        cfg.Initial,
		Step:                cfg.Step,
		StepSize:            cfg.Step,
		MaxError:            cfg.MaxError,
		ErrorLimit:          cfg.MaxError,
		ErrorTolerance:      cfg.MaxError,
		AchievedMaxError:    encoded.MaxError,
		ActualMaxError:      encoded.MaxError,
		MinMaxError:         encoded.MaxError,
		BestMaxError:        encoded.MaxError,
		MinimumMaxError:     encoded.MaxError,
		MinimalMaxError:     encoded.MaxError,
		MaxAbsError:         encoded.MaxError,
		MaxAbsoluteError:    encoded.MaxError,
		PeriodBytes:         len(encoded.Stream),
		ByteCount:           len(encoded.Stream),
		ByteLength:          len(encoded.Stream),
		StreamLength:        len(encoded.Stream),
		PeriodLength:        chosen.Span.Frames,
		LoopLength:          chosen.Span.Frames,
		FrameCount:          chosen.Span.Frames,
		SampleRate:          source.Format.Rate,
		SampleRateSnake:     source.Format.Rate,
		Rate:                source.Format.Rate,
		PeriodFramesSnake:   chosen.Span.Frames,
		PeriodBytesSnake:    len(encoded.Stream),
		SourceStartSnake:    start,
		SourceEndSnake:      end,
		SourceIntervalSnake: [2]int{start, end},
		StreamFileSnake:     "stream.bin",
		ActualMaxErrorSnake: encoded.MaxError,
		SourceStart:         start,
		SourceEnd:           end,
		Start:               start,
		End:                 end,
		SourceInterval:      [2]int{start, end},
		SourceRange:         chosen.Span,
		Source:              chosen.Span,
		Ring:                summary,
		Decoder:             summary,
		DecodeParams:        summary,
		Parameters:          summary,
	}
	return json.MarshalIndent(meta, "", "  ")
}
