package domain

import "fmt"

func validate(r Request, s Signal) error {
	if r.Context < 2 || r.Context > 32 || r.Fade == 1 || r.Fade < 0 || r.Fade > 8192 {
		return fmt.Errorf("invalid seam context or crossfade length")
	}
	if r.MinPeriod < r.Context || r.MaxPeriod < r.MinPeriod || r.MaxPeriod > s.Size {
		return fmt.Errorf("invalid period range")
	}
	if r.TargetPeak < 0 || r.TargetPeak > 1 {
		return fmt.Errorf("target peak must be in [0,1]")
	}
	if r.PeakCap != 0 {
		if r.PeakCap < 1 || r.PeakCap > 32767 {
			return fmt.Errorf("peak cap must be an integer in [1,32767]")
		}
		if r.TargetPeak != 0 {
			return fmt.Errorf("peak cap requires the target peak to be zero or omitted")
		}
		if s.Format.Channels != 2 {
			return fmt.Errorf("peak cap requires a stereo source")
		}
	}
	if !startWindow(r.Start, s.Size, r.Context) || !endWindow(r.End, s.Size, r.Context) {
		return fmt.Errorf("loop windows exceed source or search limit")
	}
	return nil
}
