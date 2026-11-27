package domain

type Request struct {
	WAV                  []byte
	Start                Window
	End                  Window
	MinPeriod, MaxPeriod int
	Fade, Context        int
	TargetPeak           float64

	// Layers optionally turns one Build call into a 2–3 layer bundled
	// build. The fields above remain the single-layer contract.
	Layers []Layer
	// Margin is the bundle pre-clipping sum bound in 0..32767 PCM units.
	Margin int
	// Marker is a convenience for callers that embed a single layer's
	// sync data directly on Request.
	Marker int
}
type Window struct{ First, Last int }
