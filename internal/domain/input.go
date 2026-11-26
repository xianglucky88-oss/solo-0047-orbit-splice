package domain

type Request struct {
	WAV                  []byte
	Start                Window
	End                  Window
	MinPeriod, MaxPeriod int
	Fade, Context        int
	TargetPeak           float64
	// PeakCap enables the stereo master mode when non-zero: an integer
	// peak limit in PCM code units (1–32767) shared by both channels.
	// It requires TargetPeak to be zero or omitted.
	PeakCap int
}
type Window struct{ First, Last int }
