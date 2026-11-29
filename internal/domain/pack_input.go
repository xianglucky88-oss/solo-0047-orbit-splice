package domain

// PackRequest asks for a pack of loop variants drawn from non-overlapping
// source regions of one recording. At most one candidate is taken per region.
type PackRequest struct {
	WAV        []byte
	Regions    []RegionSpec
	Count      int
	MinPeak    int
	MaxPeak    int
	MaxSeamGap int
}

// RegionSpec describes one non-overlapping source interval [Lower, Upper)
// together with the same search-window and period constraints used by a
// single build.
type RegionSpec struct {
	Lower, Upper         int
	Start, End           Window
	MinPeriod, MaxPeriod int
	Fade, Context        int
}
