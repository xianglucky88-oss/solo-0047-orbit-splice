package domain

import "fmt"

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
	if r.Protection != nil {
		if err := validateProtection(*r.Protection, n, r.Fade); err != nil {
			return err
		}
	}
	return nil
}

func validateProtection(p Protection, n, fade int) error {
	if fade < 2 {
		return fmt.Errorf("protection mode requires a crossfade of at least two frames")
	}
	if p.ProtectedFirst < 0 || p.ProtectedFirst >= n || p.ProtectedLast < 0 || p.ProtectedLast >= n {
		return fmt.Errorf("protected frame markers are out of source range")
	}
	if p.WeightStep <= 0 || p.WeightStep > 1 {
		return fmt.Errorf("weight step limit must be within (0,1]")
	}
	if p.DiffCap < 0 || p.DiffCap > 65535 {
		return fmt.Errorf("adjacent code difference cap must be within [0,65535]")
	}
	return nil
}
