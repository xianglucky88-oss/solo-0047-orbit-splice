package domain

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestWorkedExampleSamples(t *testing.T) {
	req := PackRequest{
		WAV: exampleWAV(t), Count: 2,
		MinPeak: 100, MaxPeak: 200, MaxSeamGap: 0,
		Regions: []RegionSpec{specRegion(0, 4), specRegion(4, 8), specRegion(8, 12)},
	}
	archive, err := BuildPack(req)
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	var edit PackEdit
	var wavs [][]int16
	for _, f := range zr.File {
		rc, _ := f.Open()
		buf := make([]byte, f.UncompressedSize64)
		_, _ = rc.Read(buf)
		rc.Close()
		if f.Name == "edit.json" {
			if err := json.Unmarshal(buf, &edit); err != nil {
				t.Fatal(err)
			}
		} else {
			data := buf[44:]
			row := make([]int16, len(data)/2)
			for i := range row {
				row[i] = int16(binary.LittleEndian.Uint16(data[2*i:]))
			}
			wavs = append(wavs, row)
		}
	}
	if len(wavs) != 2 {
		t.Fatalf("want 2 wavs, got %d", len(wavs))
	}
	for i, row := range wavs {
		peak := 0
		for _, s := range row {
			peak = max(peak, abs16(s))
		}
		if peak < 100 || peak > 200 {
			t.Errorf("variant %d peak %d outside [100,200]", i, peak)
		}
		if abs16(row[0]) != 100 || abs16(row[len(row)-1]) != 100 {
			t.Errorf("variant %d endpoints %d,%d must both be 100", i, row[0], row[len(row)-1])
		}
		t.Logf("variant %d region %d samples %v", i, edit.Variants[i].Region, row)
	}
	// Chosen regions must be 0 and 2 (region 1 with negative endpoints cannot
	// join at gap 0).
	regions := map[int]bool{}
	for _, note := range edit.Variants {
		regions[note.Region] = true
	}
	if !regions[0] || !regions[2] || len(regions) != 2 {
		t.Errorf("expected regions 0 and 2, got %v", regions)
	}
	for _, check := range edit.SeamChecks {
		if check.Gap != 0 {
			t.Errorf("seam %d->%d gap %d", check.From, check.To, check.Gap)
		}
	}
	for _, note := range edit.Variants {
		if note.Gain <= 0 || note.Gain > 8 {
			t.Errorf("gain %v out of (0,8]", note.Gain)
		}
	}
}
