package domain

type Request struct {
	WAV                  []byte
	Start                Window
	End                  Window
	MinPeriod, MaxPeriod int
	Fade, Context        int
	TargetPeak           float64
	Protection           *Protection
}
type Window struct{ First, Last int }

// Protection 开启保护模式：由音效师标记的一段连续源帧（可跨回绕点），
// 并约束淡变权重的单帧增量上限（WeightStep，(0,1] 内的权重单位）
// 与成品相邻 PCM16 码值差上限（DiffCap，码值单位）。
type Protection struct {
	ProtectedFirst int
	ProtectedLast  int
	WeightStep     float64
	DiffCap        int
}
