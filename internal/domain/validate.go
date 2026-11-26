package domain

import "fmt"

func deviceRateError(rate int) error {
	return fmt.Errorf("device build requires a PCM source of at least %d Hz; got %d Hz", DeviceRate, rate)
}

func validate(r Request, n int) error {
	if r.Context < 2 || r.Context > 32 || r.Fade == 1 || r.Fade < 0 || r.Fade > 8192 {
		return fmt.Errorf("invalid seam context or crossfade length")
	}
	if r.MinPeriod < r.Context || r.MaxPeriod < r.MinPeriod || r.MaxPeriod > n {
		return fmt.Errorf("invalid period range")
	}
	if r.TargetPeak < 0 || r.TargetPeak > 1 {
		return fmt.Errorf("target peak must be in [0,1]")
	}
	if !startWindow(r.Start, n, r.Context) || !endWindow(r.End, n, r.Context) {
		return fmt.Errorf("loop windows exceed source or search limit")
	}
	return nil
}
