package domain

import "math"

type ChannelMeter struct{ Peak, RMS, DC float64 }

func levels(s Signal) []ChannelMeter {
	out := make([]ChannelMeter, s.Format.Channels)
	for c := range out {
		for i := range s.Size {
			v := s.at(i, c)
			out[c].Peak = max(out[c].Peak, math.Abs(v))
			out[c].DC += v
		}
		out[c].DC /= float64(s.Size)
		out[c].RMS = windowLevel(s, 0, s.Size, c)
	}
	return out
}
