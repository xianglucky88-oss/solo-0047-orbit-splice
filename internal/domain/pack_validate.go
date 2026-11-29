package domain

import "fmt"

func validatePack(r PackRequest, n int) error {
	if len(r.Regions) < 2 || len(r.Regions) > 6 {
		return fmt.Errorf("pack needs between two and six source regions")
	}
	if r.Count < 2 || r.Count > len(r.Regions) {
		return fmt.Errorf("variant count must be at least two and not exceed region count")
	}
	if r.MinPeak < 1 || r.MaxPeak > 32767 || r.MinPeak > r.MaxPeak {
		return fmt.Errorf("peak bounds must stay inside [1,32767] and be ordered")
	}
	if r.MaxSeamGap < 0 || r.MaxSeamGap > 32767 {
		return fmt.Errorf("seam gap limit out of range")
	}
	previous := 0
	for i, spec := range r.Regions {
		if err := validateRegion(spec, n); err != nil {
			return err
		}
		if i > 0 && spec.Lower < previous {
			return fmt.Errorf("source regions must not overlap")
		}
		previous = spec.Upper
	}
	return nil
}

func validateRegion(spec RegionSpec, n int) error {
	if spec.Lower < 0 || spec.Upper <= spec.Lower || spec.Upper > n {
		return fmt.Errorf("region bounds exceed source or are empty")
	}
	if spec.Context < 2 || spec.Context > 32 || spec.Fade == 1 || spec.Fade < 0 || spec.Fade > 8192 {
		return fmt.Errorf("invalid seam context or crossfade length")
	}
	if spec.MinPeriod < spec.Context || spec.MaxPeriod < spec.MinPeriod || spec.MaxPeriod > n {
		return fmt.Errorf("invalid period range")
	}
	if !regionStartWindow(spec.Start, spec, spec.Context) || !regionEndWindow(spec.End, spec, spec.Context) {
		return fmt.Errorf("loop windows must stay inside their region with context margin")
	}
	return nil
}

func regionStartWindow(w Window, spec RegionSpec, k int) bool {
	return widthsOK(w) && w.First >= spec.Lower && w.Last <= spec.Upper-k
}

func regionEndWindow(w Window, spec RegionSpec, k int) bool {
	return widthsOK(w) && w.First >= spec.Lower+k && w.Last <= spec.Upper
}
