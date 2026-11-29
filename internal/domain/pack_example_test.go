package domain

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"testing"
)

func exampleWAV(t *testing.T) []byte {
	t.Helper()
	samples := []int16{
		800, 800, 800, 800,
		-600, -600, -600, -600,
		1200, 2400, 2400, 1200,
	}
	data := make([]byte, 2*len(samples))
	for i, sample := range samples {
		binary.LittleEndian.PutUint16(data[2*i:], uint16(sample))
	}
	out := make([]byte, 44+len(data))
	u32, u16 := binary.LittleEndian.PutUint32, binary.LittleEndian.PutUint16
	copy(out, "RIFF")
	u32(out[4:], uint32(len(out)-8))
	copy(out[8:], "WAVEfmt ")
	u32(out[16:], 16)
	u16(out[20:], 1)
	u16(out[22:], 1)
	u32(out[24:], 8000)
	u32(out[28:], 16000)
	u16(out[32:], 2)
	u16(out[34:], 16)
	copy(out[36:], "data")
	u32(out[40:], uint32(len(data)))
	copy(out[44:], data)
	return out
}

func specRegion(lower, upper int) RegionSpec {
	return RegionSpec{
		Lower: lower, Upper: upper,
		Start:     Window{First: lower, Last: lower},
		End:       Window{First: upper, Last: upper},
		MinPeriod: 4, MaxPeriod: 4, Fade: 0, Context: 2,
	}
}

func TestWorkedExampleTwoVariants(t *testing.T) {
	req := PackRequest{
		WAV: exampleWAV(t), Count: 2,
		MinPeak: 100, MaxPeak: 200, MaxSeamGap: 0,
		Regions: []RegionSpec{specRegion(0, 4), specRegion(4, 8), specRegion(8, 12)},
	}
	archive, err := BuildPack(req)
	if err != nil {
		t.Fatalf("BuildPack: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["edit.json"] || !names["variant-0.wav"] || !names["variant-1.wav"] {
		t.Fatalf("unexpected archive contents: %v", names)
	}
	if names["variant-2.wav"] {
		t.Fatal("archive must hold exactly two variants")
	}
}

func TestWorkedExampleThreeRejected(t *testing.T) {
	req := PackRequest{
		WAV: exampleWAV(t), Count: 3,
		MinPeak: 100, MaxPeak: 200, MaxSeamGap: 0,
		Regions: []RegionSpec{specRegion(0, 4), specRegion(4, 8), specRegion(8, 12)},
	}
	if _, err := BuildPack(req); err == nil {
		t.Fatal("three-variant pack must be rejected")
	}
}
