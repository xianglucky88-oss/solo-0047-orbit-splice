package domain

import "encoding/json"

type Request struct {
	WAV                  []byte
	Start                Window
	End                  Window
	MinPeriod, MaxPeriod int
	Fade, Context        int
	TargetPeak           float64

	// Backup rescue inputs. The canonical JSON names mirror the WAV field and
	// Range/Window vocabulary already used by the build contract. Ambiguous
	// collection shapes are accepted as any and normalized before use, which
	// keeps both compact HTTP forms and Go call-site aliases compatible.
	BackupWAV        []byte `json:"BackupWAV,omitempty"`
	Backup           any    `json:"Backup,omitempty"`
	BackupAudio      []byte `json:"BackupAudio,omitempty"`
	BackupWave       []byte `json:"BackupWave,omitempty"`
	RescueWAV        []byte `json:"RescueWAV,omitempty"`
	RescueAudio      []byte `json:"RescueAudio,omitempty"`
	SourceBackup     []byte `json:"SourceBackup,omitempty"`
	AltWAV           []byte `json:"AltWAV,omitempty"`
	MissingRanges    any    `json:"MissingRanges,omitempty"`
	Missing          any    `json:"Missing,omitempty"`
	MissingSegments  any    `json:"MissingSegments,omitempty"`
	MissingIntervals any    `json:"MissingIntervals,omitempty"`
	MissingSpans     any    `json:"MissingSpans,omitempty"`
	MissingRegions   any    `json:"MissingRegions,omitempty"`
	MissingFrames    any    `json:"MissingFrames,omitempty"`
	LostFrames       any    `json:"LostFrames,omitempty"`
	Dropouts         any    `json:"Dropouts,omitempty"`
	BadFrames        any    `json:"BadFrames,omitempty"`
	Gaps             any    `json:"Gaps,omitempty"`
	Offsets          any    `json:"Offsets,omitempty"`
	BackupOffsets    any    `json:"BackupOffsets,omitempty"`
	OffsetCandidates any    `json:"OffsetCandidates,omitempty"`
	AllowedOffsets   any    `json:"AllowedOffsets,omitempty"`
	OffsetList       any    `json:"OffsetList,omitempty"`
	FrameOffsets     any    `json:"FrameOffsets,omitempty"`
	AlignmentOffsets any    `json:"AlignmentOffsets,omitempty"`
	OffsetRange      any    `json:"OffsetRange,omitempty"`
	OffsetWindow     any    `json:"OffsetWindow,omitempty"`
	ShiftRange       any    `json:"ShiftRange,omitempty"`
	Shifts           any    `json:"Shifts,omitempty"`
	Period           any    `json:"Period,omitempty"`
	PeriodRange      any    `json:"PeriodRange,omitempty"`
	Rescue           any    `json:"Rescue,omitempty"`
	BackupOptions    any    `json:"BackupOptions,omitempty"`
	RescueOptions    any    `json:"RescueOptions,omitempty"`
	rawRequest       map[string]json.RawMessage
	reliable         []bool
	rescueReport     *RescueReport
	rescueProvided   bool
	rescueDisabled   bool
}

type Window struct{ First, Last int }

// FrameRange is the vocabulary already used by Range; the alias gives callers
// a descriptive name for submitted missing-frame segments.
type FrameRange = Range

// Ranges accepts both domain range objects and compact JSON forms such as
// [start,end] pairs and flat lists of individual frame indices.
type Ranges []Range
