package domain

import (
	"fmt"
	"sort"
)

// RescueReport records the deterministic backup alignment decision. It is
// intentionally value-only so it can be embedded in edit.json later.
type RescueReport struct {
	Active           bool   `json:"Active"`
	QualifiedOffsets []int  `json:"QualifiedOffsets"`
	RestoredFrames   []int  `json:"RestoredFrames"`
	MissingFrames    []int  `json:"MissingFrames"`
	Status           string `json:"Status"`
}

type rescueSpec struct {
	backup  []byte
	missing []Range
	offsets []int
}

type rescueResult struct {
	signal   Signal
	reliable []bool
	report   RescueReport
}

// applyBackupRescue decodes and aligns the backup, then repairs only frames on
// which every qualified offset agrees. The returned reliability slice is nil
// when the request does not use the rescue option.
func applyBackupRescue(main Signal, r Request) (*rescueResult, error) {
	spec, active, disabled, err := rescueSpecFromRequest(r)
	if err != nil {
		return nil, err
	}
	if !active || disabled {
		return nil, nil
	}
	if len(spec.backup) == 0 {
		return nil, fmt.Errorf("backup WAV is required for rescue")
	}
	backup, err := decodeBackupWAV(spec.backup)
	if err != nil {
		return nil, fmt.Errorf("invalid backup WAV: %w", err)
	}
	if backup.Format != main.Format {
		return nil, fmt.Errorf("backup WAV must use the same sample rate and channel count")
	}

	n := main.Size
	missing := make([]bool, n)
	report := RescueReport{Active: true, Status: "no-qualified-offset"}
	for _, seg := range spec.missing {
		if seg.Start < 0 || seg.End < seg.Start || seg.End > n {
			return nil, fmt.Errorf("missing frame range is outside the main recording")
		}
		for f := seg.Start; f < seg.End; f++ {
			if !missing[f] {
				missing[f] = true
				report.MissingFrames = append(report.MissingFrames, f)
			}
		}
	}
	sort.Ints(report.MissingFrames)
	if len(spec.offsets) > 128 {
		return nil, fmt.Errorf("backup offset range may contain at most 128 integers")
	}

	type aligned struct{ offset, lo, hi int }
	var qualified []aligned
	for _, off := range spec.offsets {
		lo := max(0, off)
		hi := min(n, off+backup.Size)
		if lo >= hi {
			continue
		}
		intactFrames := 0
		ok := true
		for f := lo; f < hi && ok; f++ {
			if missing[f] {
				continue
			}
			bf := f - off
			for ch := range main.Format.Channels {
				if main.at(f, ch) != backup.at(bf, ch) {
					ok = false
					break
				}
			}
			if ok {
				intactFrames++
			}
		}
		if ok && intactFrames >= 2 {
			qualified = append(qualified, aligned{off, lo, hi})
			report.QualifiedOffsets = append(report.QualifiedOffsets, off)
		}
	}

	repaired := main
	repaired.Values = append([]float64(nil), main.Values...)
	reliable := make([]bool, n)
	for f := range n {
		reliable[f] = !missing[f]
	}

	if len(qualified) > 0 {
		for f := range report.MissingFrames {
			frame := report.MissingFrames[f]
			allCover := true
			var want []float64
			agrees := true
			for qi, q := range qualified {
				bf := frame - q.offset
				if bf < 0 || bf >= backup.Size {
					allCover = false
					break
				}
				if qi == 0 {
					want = backup.Values[bf*backup.Format.Channels : (bf+1)*backup.Format.Channels]
					continue
				}
				got := backup.Values[bf*backup.Format.Channels : (bf+1)*backup.Format.Channels]
				for ch := range want {
					if got[ch] != want[ch] {
						agrees = false
						break
					}
				}
				if !agrees {
					break
				}
			}
			if allCover && agrees {
				copy(repaired.Values[frame*main.Format.Channels:], want)
				reliable[frame] = true
				report.RestoredFrames = append(report.RestoredFrames, frame)
			}
		}
	}
	if len(report.RestoredFrames) > 0 {
		report.Status = "restored"
	} else if len(qualified) > 0 {
		report.Status = "no-consistent-frame"
	}
	return &rescueResult{repaired, reliable, report}, nil
}

func intervalReliable(reliable []bool, span Range) bool {
	if reliable == nil {
		return true
	}
	for f := span.Start; f < span.End; f++ {
		if f < 0 || f >= len(reliable) || !reliable[f] {
			return false
		}
	}
	return true
}
