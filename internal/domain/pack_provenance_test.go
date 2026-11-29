package domain

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"
)

// TestPackProvenance verifies each delivered WAV corresponds exactly to its
// declared source span: with Fade=0 the output is the source segment starting
// at Span.Start for PeriodFrames, after the recorded gain and quantization.
func TestPackProvenance(t *testing.T) {
	wav := synthWAV(nil, 16000, 1, 120, 77)
	specs := make([]RegionSpec, 3)
	for i := range specs {
		lo, hi := i*40, (i+1)*40
		specs[i] = RegionSpec{
			Lower: lo, Upper: hi,
			Start: Window{lo + 2, lo + 5}, End: Window{hi - 5, hi - 2},
			MinPeriod: 20, MaxPeriod: 40, Fade: 0, Context: 2,
		}
	}
	req := PackRequest{WAV: wav, Regions: specs, Count: 3, MinPeak: 30, MaxPeak: 20000, MaxSeamGap: 5000}
	archive, err := BuildPack(req)
	if err != nil {
		t.Fatal(err)
	}
	source, err := decode(wav)
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	var edit PackEdit
	outs := map[string][]int16{}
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
		outs[f.Name] = row
	}
	for _, note := range edit.Variants {
		row := outs[note.File]
		if len(row) != note.Period {
			t.Fatalf("%s period %d != samples %d", note.File, note.Period, len(row))
		}
		spec := specs[note.Region]
		if note.Span.Start < spec.Lower || note.Span.End > spec.Upper {
			t.Fatalf("%s span escapes its region", note.File)
		}
		for k, got := range row {
			want := toPCM(source.at(note.Span.Start+k, 0) * note.Gain)
			if got != want {
				t.Fatalf("%s sample %d: got %d want %d", note.File, k, got, want)
			}
		}
	}
}
