package domain

type Edit struct {
	Schema                                              string
	Format                                              Format
	SourceFrames, PeriodFrames, FadeFrames, OriginFrame int
	Selected                                            Choice
	ChannelMeters                                       []ChannelMeter
	OutputJump, OutputSlope, Gain                       float64
	Rescue                                              *RescueReport `json:"Rescue,omitempty"`
}

func describe(source, output Signal, r Request, chosen Choice, gain float64) Edit {
	jump, slope := steps(output, 0, output.Size-1)
	return Edit{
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
		Rescue:        r.rescueReport,
	}
}
