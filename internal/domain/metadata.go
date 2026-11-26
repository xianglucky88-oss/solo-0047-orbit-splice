package domain

type Edit struct {
	Schema                                              string
	Format                                              Format
	SourceFrames, PeriodFrames, FadeFrames, OriginFrame int
	Selected                                            Choice
	ChannelMeters                                       []ChannelMeter
	OutputJump, OutputSlope, Gain                       float64
	StereoMaster                                        *StereoQC `json:",omitempty"`
}

func describe(source, output Signal, r Request, chosen Choice, gain float64, stereo *StereoQC) Edit {
	jump, slope := steps(output, 0, output.Size-1)
	return Edit{"loop-master/v1", output.Format, source.Size, output.Size, r.Fade, chosen.Span.Start + r.Fade, chosen, levels(output), jump, slope, gain, stereo}
}
