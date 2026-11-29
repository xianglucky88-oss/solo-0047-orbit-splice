package domain

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math/rand"
	"testing"
)

func synthWAV(t *testing.T, rate, channels, frames int, seed int64) []byte {
	if t != nil {
		t.Helper()
	}
	rng := rand.New(rand.NewSource(seed))
	total := frames * channels
	samples := make([]int16, total)
	for i := range samples {
		samples[i] = int16(rng.Intn(4000) - 2000)
	}
	data := make([]byte, 2*total)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(data[2*i:], uint16(s))
	}
	out := make([]byte, 44+len(data))
	u32, u16 := binary.LittleEndian.PutUint32, binary.LittleEndian.PutUint16
	copy(out, "RIFF")
	u32(out[4:], uint32(len(out)-8))
	copy(out[8:], "WAVEfmt ")
	u32(out[16:], 16)
	u16(out[20:], 1)
	u16(out[22:], uint16(channels))
	u32(out[24:], uint32(rate))
	u32(out[28:], uint32(rate*channels*2))
	u16(out[32:], uint16(channels*2))
	u16(out[34:], 16)
	copy(out[36:], "data")
	u32(out[40:], uint32(len(data)))
	copy(out[44:], data)
	return out
}

func extractPack(t *testing.T, archive []byte) (PackEdit, [][]int16) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var edit PackEdit
	wavs := [][]int16{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		buf := make([]byte, f.UncompressedSize64)
		_, _ = rc.Read(buf)
		rc.Close()
		if f.Name == "edit.json" {
			if err := json.Unmarshal(buf, &edit); err != nil {
				t.Fatal(err)
			}
			continue
		}
		data := buf[44:]
		row := make([]int16, len(data)/2)
		for i := range row {
			row[i] = int16(binary.LittleEndian.Uint16(data[2*i:]))
		}
		wavs = append(wavs, row)
	}
	return edit, wavs
}

func TestPackInvariants(t *testing.T) {
	const frames = 240
	wav := synthWAV(t, 16000, 2, frames, 42)
	specs := make([]RegionSpec, 4)
	for i := range specs {
		lo, hi := i*60, (i+1)*60
		specs[i] = RegionSpec{
			Lower: lo, Upper: hi,
			Start:     Window{First: lo + 4, Last: lo + 8},
			End:       Window{First: hi - 8, Last: hi - 4},
			MinPeriod: 30, MaxPeriod: 60, Fade: 4, Context: 2,
		}
	}
	req := PackRequest{
		WAV: wav, Regions: specs, Count: 3,
		MinPeak: 200, MaxPeak: 8000, MaxSeamGap: 400,
	}
	archive, err := BuildPack(req)
	if err != nil {
		t.Fatalf("BuildPack: %v", err)
	}
	edit, wavs := extractPack(t, archive)
	if edit.Count != 3 || len(wavs) != 3 {
		t.Fatalf("want 3 variants, got %d", len(wavs))
	}
	if edit.Schema != "variant-pack/v1" {
		t.Errorf("schema %q", edit.Schema)
	}
	for i, row := range wavs {
		peak := 0
		for _, s := range row {
			peak = max(peak, abs16(s))
		}
		if peak < req.MinPeak || peak > req.MaxPeak {
			t.Errorf("variant %d peak %d outside bounds", i, peak)
		}
		if edit.Variants[i].Gain <= 0 || edit.Variants[i].Gain > 8 {
			t.Errorf("variant %d illegal gain %v", i, edit.Variants[i].Gain)
		}
		if edit.Variants[i].Peak != peak {
			t.Errorf("metadata peak %d != measured %d", edit.Variants[i].Peak, peak)
		}
	}
	// Every ordered seam, including self-join, must respect the gap limit.
	ch := 2
	for i, tail := range wavs {
		for j, head := range wavs {
			for c := range ch {
				gap := abs16(tail[(len(tail)-ch)+c] - head[c])
				if gap > req.MaxSeamGap {
					t.Errorf("seam %d->%d ch %d gap %d", i, j, c, gap)
				}
			}
		}
	}
	// Regions used must be distinct and in increasing order.
	last := -1
	for _, note := range edit.Variants {
		if note.Region <= last {
			t.Errorf("regions not strictly increasing: %d after %d", note.Region, last)
		}
		last = note.Region
	}
}

func TestPackOverlapRejected(t *testing.T) {
	wav := synthWAV(t, 8000, 1, 64, 7)
	specs := []RegionSpec{
		{Lower: 0, Upper: 40, Start: Window{0, 2}, End: Window{36, 38}, MinPeriod: 20, MaxPeriod: 40, Fade: 0, Context: 2},
		{Lower: 30, Upper: 64, Start: Window{32, 34}, End: Window{60, 62}, MinPeriod: 20, MaxPeriod: 40, Fade: 0, Context: 2},
	}
	req := PackRequest{WAV: wav, Regions: specs, Count: 2, MinPeak: 10, MaxPeak: 30000, MaxSeamGap: 1000}
	if _, err := BuildPack(req); err == nil {
		t.Fatal("overlapping regions must be rejected")
	}
}

func TestPackValidation(t *testing.T) {
	wav := synthWAV(t, 8000, 1, 64, 7)
	good := func() PackRequest {
		specs := []RegionSpec{
			{Lower: 0, Upper: 32, Start: Window{0, 2}, End: Window{28, 30}, MinPeriod: 16, MaxPeriod: 32, Fade: 0, Context: 2},
			{Lower: 32, Upper: 64, Start: Window{34, 36}, End: Window{60, 62}, MinPeriod: 16, MaxPeriod: 32, Fade: 0, Context: 2},
		}
		return PackRequest{WAV: wav, Regions: specs, Count: 2, MinPeak: 1, MaxPeak: 32767, MaxSeamGap: 32767}
	}
	cases := []func(*PackRequest){
		func(r *PackRequest) { r.Count = 1 },
		func(r *PackRequest) { r.Count = 3 },
		func(r *PackRequest) { r.MinPeak = 0 },
		func(r *PackRequest) { r.MaxPeak = 32768 },
		func(r *PackRequest) { r.MinPeak, r.MaxPeak = 100, 50 },
		func(r *PackRequest) { r.MaxSeamGap = -1 },
		func(r *PackRequest) { r.Regions = r.Regions[:1] },
		func(r *PackRequest) { r.Regions = append(r.Regions, r.Regions[0]) },
	}
	for i, mutate := range cases {
		req := good()
		mutate(&req)
		if _, err := BuildPack(req); err == nil {
			t.Errorf("case %d should have been rejected", i)
		}
	}
}

func TestPackMaxSizePerforms(t *testing.T) {
	const frames = 480
	wav := synthWAV(t, 48000, 2, frames, 99)
	specs := make([]RegionSpec, 6)
	for i := range specs {
		lo, hi := i*80, (i+1)*80
		specs[i] = RegionSpec{
			Lower: lo, Upper: hi,
			Start:     Window{First: lo + 2, Last: lo + 6},
			End:       Window{First: hi - 6, Last: hi - 2},
			MinPeriod: 40, MaxPeriod: 80, Fade: 2, Context: 2,
		}
	}
	req := PackRequest{
		WAV: wav, Regions: specs, Count: 6,
		MinPeak: 50, MaxPeak: 30000, MaxSeamGap: 2000,
	}
	archive, err := BuildPack(req)
	if err != nil {
		t.Fatalf("max-size pack: %v", err)
	}
	edit, wavs := extractPack(t, archive)
	if len(wavs) != 6 {
		t.Fatalf("want 6 variants, got %d", len(wavs))
	}
	_ = edit
}
