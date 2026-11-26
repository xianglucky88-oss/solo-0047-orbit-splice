package domain

type Edit struct {
	Schema        string
	Format        Format
	SourceFrames  int
	PeriodFrames  int
	FadeFrames    int
	OriginFrame   int
	Selected      Choice
	ChannelMeters []ChannelMeter
	OutputJump    float64
	OutputSlope   float64
	Gain          float64

	Device            *DeviceReport `json:"Device,omitempty"`
	DeviceRate        int           `json:"DeviceRate,omitempty"`
	DeviceSampleRate  int           `json:"DeviceSampleRate,omitempty"`
	DeviceFrames      int           `json:"DeviceFrames,omitempty"`
	DeviceFrameCount  int           `json:"DeviceFrameCount,omitempty"`
	FrameBudget       int           `json:"FrameBudget,omitempty"`
	DeviceFrameBudget int           `json:"DeviceFrameBudget,omitempty"`
	MaxDeviceFrames   int           `json:"MaxDeviceFrames,omitempty"`
	DeviceFrameLimit  int           `json:"DeviceFrameLimit,omitempty"`
	SourceRate        int           `json:"SourceRate,omitempty"`
	SourceFormat      *Format       `json:"SourceFormat,omitempty"`
	SourceStartFrame  *int          `json:"SourceStartFrame,omitempty"`
	SourceEndFrame    *int          `json:"SourceEndFrame,omitempty"`
	SourceStart       *int          `json:"SourceStart,omitempty"`
	SourceEnd         *int          `json:"SourceEnd,omitempty"`
	StartFrame        *int          `json:"StartFrame,omitempty"`
	EndFrame          *int          `json:"EndFrame,omitempty"`
}

// DeviceReport records the source seam and exact hardware frame count.
type DeviceReport struct {
	Rate             int    `json:"Rate"`
	SampleRate       int    `json:"SampleRate"`
	DeviceSampleRate int    `json:"DeviceSampleRate"`
	Frames           int    `json:"Frames"`
	DeviceFrames     int    `json:"DeviceFrames"`
	FrameCount       int    `json:"FrameCount"`
	FrameBudget      int    `json:"FrameBudget,omitempty"`
	MaxDeviceFrames  int    `json:"MaxDeviceFrames,omitempty"`
	SourceRate       int    `json:"SourceRate"`
	SourceStartFrame int    `json:"SourceStartFrame"`
	SourceEndFrame   int    `json:"SourceEndFrame"`
	SourceStart      int    `json:"SourceStart"`
	SourceEnd        int    `json:"SourceEnd"`
	StartFrame       int    `json:"StartFrame"`
	EndFrame         int    `json:"EndFrame"`
	SourcePeriod     int    `json:"SourcePeriodFrames"`
	PeriodFrames     int    `json:"PeriodFrames"`
	OriginFrame      int    `json:"OriginFrame"`
	OutputWAV        string `json:"OutputWAV,omitempty"`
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

	if device, err := r.deviceSettings(); err == nil && device.enabled {
		start := chosen.Span.Start
		end := chosen.Span.End
		startPointer, endPointer := &start, &end
		edit.DeviceRate = DeviceRate
		edit.DeviceSampleRate = DeviceRate
		edit.DeviceFrames = output.Size
		edit.DeviceFrameCount = output.Size
		edit.FrameBudget = device.budget
		edit.DeviceFrameBudget = device.budget
		edit.MaxDeviceFrames = device.budget
		edit.DeviceFrameLimit = device.budget
		edit.SourceRate = source.Format.Rate
		edit.SourceFormat = &source.Format
		edit.SourceStartFrame = startPointer
		edit.SourceEndFrame = endPointer
		edit.SourceStart = startPointer
		edit.SourceEnd = endPointer
		edit.StartFrame = startPointer
		edit.EndFrame = endPointer
		edit.Device = &DeviceReport{
			Rate:             DeviceRate,
			SampleRate:       DeviceRate,
			DeviceSampleRate: DeviceRate,
			Frames:           output.Size,
			DeviceFrames:     output.Size,
			FrameCount:       output.Size,
			FrameBudget:      device.budget,
			MaxDeviceFrames:  device.budget,
			SourceRate:       source.Format.Rate,
			SourceStartFrame: start,
			SourceEndFrame:   end,
			SourceStart:      start,
			SourceEnd:        end,
			StartFrame:       start,
			EndFrame:         end,
			SourcePeriod:     chosen.Span.Frames,
			PeriodFrames:     output.Size,
			OriginFrame:      edit.OriginFrame,
		}
	}
	return edit
}
