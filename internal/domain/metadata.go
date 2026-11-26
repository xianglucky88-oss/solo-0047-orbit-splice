package domain

type Edit struct {
	Schema                                              string
	Format                                              Format
	SourceFrames, PeriodFrames, FadeFrames, OriginFrame int
	Selected                                            Choice
	ChannelMeters                                       []ChannelMeter
	OutputJump, OutputSlope, Gain                       float64
	Protection                                          *ProtectionReport
}

// ProtectionReport 标明保护帧位置（源帧号与成品帧号）及交叠段实际权重。
type ProtectionReport struct {
	ProtectedSourceFrames []int
	ProtectedOutputFrames []int
	Weights               []float64
	WeightStep            float64
	DiffCap               int
}

func describe(source, output Signal, r Request, chosen Choice, gain float64) Edit {
	jump, slope := steps(output, 0, output.Size-1)
	edit := Edit{
		Schema:        "loop-master/v1",
		Format:        output.Format,
		SourceFrames:  source.Size,
		PeriodFrames:  output.Size,
		FadeFrames:    r.Fade,
		OriginFrame:   chosen.Span.Start + r.Fade,
		Selected:      chosen,
		ChannelMeters: levels(output),
		OutputJump:    jump,
		OutputSlope:   slope,
		Gain:          gain,
	}
	if r.Protection != nil && chosen.Plan != nil {
		edit.Protection = &ProtectionReport{
			ProtectedSourceFrames: append([]int(nil), chosen.Plan.srcFrames...),
			ProtectedOutputFrames: append([]int(nil), chosen.Plan.outFrames...),
			Weights:               append([]float64(nil), chosen.Plan.weights...),
			WeightStep:            r.Protection.WeightStep,
			DiffCap:               r.Protection.DiffCap,
		}
	}
	return edit
}
