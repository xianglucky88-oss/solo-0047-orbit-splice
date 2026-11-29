package domain

import "testing"

func TestPackGainCapRejects(t *testing.T) {
	// Two regions whose only feasible gain would exceed 8x because the peak
	// lower bound is above what 8x can reach.
	wav := synthWAV(nil, 8000, 1, 32, 11)
	specs := []RegionSpec{
		{Lower: 0, Upper: 16, Start: Window{0, 0}, End: Window{14, 14}, MinPeriod: 8, MaxPeriod: 16, Fade: 0, Context: 2},
		{Lower: 16, Upper: 32, Start: Window{18, 18}, End: Window{30, 30}, MinPeriod: 8, MaxPeriod: 16, Fade: 0, Context: 2},
	}
	// Source peak is at most ~2000/32768 ~ 0.061. To force peak >= 30000 needs
	// gain ~15, above the 8x cap.
	req := PackRequest{WAV: wav, Regions: specs, Count: 2, MinPeak: 30000, MaxPeak: 32767, MaxSeamGap: 100}
	if _, err := BuildPack(req); err == nil {
		t.Fatal("pack requiring gain above 8x must be rejected")
	}
}

func TestPackStereoPreservesChannels(t *testing.T) {
	wav := synthWAV(nil, 44100, 2, 120, 21)
	specs := make([]RegionSpec, 3)
	for i := range specs {
		lo, hi := i*40, (i+1)*40
		specs[i] = RegionSpec{
			Lower: lo, Upper: hi,
			Start: Window{lo + 2, lo + 4}, End: Window{hi - 4, hi - 2},
			MinPeriod: 20, MaxPeriod: 40, Fade: 0, Context: 2,
		}
	}
	req := PackRequest{WAV: wav, Regions: specs, Count: 2, MinPeak: 50, MaxPeak: 25000, MaxSeamGap: 3000}
	archive, err := BuildPack(req)
	if err != nil {
		t.Fatal(err)
	}
	edit, wavs := extractPack(t, archive)
	if edit.Format.Channels != 2 || edit.Format.Rate != 44100 {
		t.Fatalf("format not preserved: %+v", edit.Format)
	}
	for _, row := range wavs {
		if len(row)%2 != 0 {
			t.Fatal("stereo row has odd sample count")
		}
	}
}

func TestPackInfeasibleSeam(t *testing.T) {
	// Constant regions with opposite-sign endpoints and a zero gap cannot join.
	samples := []int16{1000, 1000, 1000, 1000, -1000, -1000, -1000, -1000}
	wav := monoWAVBytes(8000, samples)
	specs := []RegionSpec{
		{Lower: 0, Upper: 4, Start: Window{0, 0}, End: Window{4, 4}, MinPeriod: 4, MaxPeriod: 4, Fade: 0, Context: 2},
		{Lower: 4, Upper: 8, Start: Window{4, 4}, End: Window{8, 8}, MinPeriod: 4, MaxPeriod: 4, Fade: 0, Context: 2},
	}
	req := PackRequest{WAV: wav, Regions: specs, Count: 2, MinPeak: 10, MaxPeak: 30000, MaxSeamGap: 0}
	if _, err := BuildPack(req); err == nil {
		t.Fatal("opposite-sign zero-gap join must be rejected")
	}
}

func TestPackDifferentLengths(t *testing.T) {
	wav := synthWAV(nil, 8000, 1, 120, 33)
	specs := []RegionSpec{
		{Lower: 0, Upper: 40, Start: Window{2, 4}, End: Window{30, 34}, MinPeriod: 16, MaxPeriod: 40, Fade: 0, Context: 2},
		{Lower: 40, Upper: 90, Start: Window{44, 46}, End: Window{80, 84}, MinPeriod: 24, MaxPeriod: 60, Fade: 0, Context: 2},
	}
	req := PackRequest{WAV: wav, Regions: specs, Count: 2, MinPeak: 20, MaxPeak: 20000, MaxSeamGap: 4000}
	archive, err := BuildPack(req)
	if err != nil {
		t.Fatal(err)
	}
	_, wavs := extractPack(t, archive)
	if len(wavs[0]) == len(wavs[1]) {
		t.Log("variants happen to be equal length; different ranges still accepted")
	}
}

func monoWAVBytes(rate int, samples []int16) []byte {
	data := make([]byte, 2*len(samples))
	for i, s := range samples {
		data[2*i] = byte(s)
		data[2*i+1] = byte(s >> 8)
	}
	out := make([]byte, 44+len(data))
	copy(out, "RIFF")
	copy(out[8:], "WAVEfmt ")
	out[4] = byte(36 + len(data))
	out[5] = byte((36 + len(data)) >> 8)
	out[20], out[22] = 1, 1
	out[24] = byte(rate)
	out[28] = byte(rate * 2)
	out[32], out[34] = 2, 16
	out[36], out[37], out[38], out[39] = 'd', 'a', 't', 'a'
	out[40], out[41] = byte(len(data)), byte(len(data)>>8)
	copy(out[44:], data)
	return out
}
