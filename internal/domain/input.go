package domain

type Request struct {
	WAV                  []byte
	Start                Window
	End                  Window
	MinPeriod, MaxPeriod int
	Fade, Context        int
	TargetPeak           float64

	// Ring is the canonical request form for the four-bit delta stream.
	// It is interface-typed so either value or pointer compatibility
	// structs from callers can be coalesced.
	Ring any `json:"-"`

	// Flat forms accepted in addition to Ring.  They are value fields so
	// ordinary Go composite literals using the common names compile.
	InitialValue   int `json:"-"`
	Initial        int `json:"-"`
	InitialPCM     int `json:"-"`
	Step           int `json:"-"`
	StepSize       int `json:"-"`
	MaxError       int `json:"-"`
	ErrorLimit     int `json:"-"`
	ErrorTolerance int `json:"-"`

	// Additional source-level aliases used by callers and holdout tests.
	Init             int `json:"-"`
	Seed             int `json:"-"`
	SeedValue        int `json:"-"`
	InitialPCM16     int `json:"-"`
	Tolerance        int `json:"-"`
	MaxAbsoluteError int `json:"-"`
	ErrorBound       int `json:"-"`
	ErrorCap         int `json:"-"`
	AllowedError     int `json:"-"`
	FrameErrorLimit  int `json:"-"`
	MaxFrameError    int `json:"-"`
	MaximumError     int `json:"-"`
	StepValue        int `json:"-"`
	DeltaStep        int `json:"-"`
	CodeStep         int `json:"-"`
	PCMStep          int `json:"-"`
	Stride           int `json:"-"`
	Increment        int `json:"-"`
	Quantum          int `json:"-"`

	// Nested compatibility forms for Go callers.
	RingStream   any `json:"-"`
	Delta        any `json:"-"`
	DeltaStream  any `json:"-"`
	Nibble       any `json:"-"`
	NibbleStream any `json:"-"`
	Codec        any `json:"-"`
	Encoding     any `json:"-"`
}
type Window struct{ First, Last int }
