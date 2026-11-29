package service

import (
	"encoding/binary"
	"net/http"

	"example.local/orbit-splice/internal/domain"
)

// packExample mirrors the worked example from the contract: an 8 kHz mono
// recording of three contiguous four-frame regions starting at frame 0 with
// fixed endpoints. Region one is four 800s, region two four -600s and region
// three 1200, 2400, 2400, 1200.
func (s *Service) packExample(w http.ResponseWriter, _ *http.Request) {
	samples := []int16{
		800, 800, 800, 800,
		-600, -600, -600, -600,
		1200, 2400, 2400, 1200,
	}
	req := domain.PackRequest{
		WAV:        monoWAV(8000, samples),
		Count:      2,
		MinPeak:    100,
		MaxPeak:    200,
		MaxSeamGap: 0,
		Regions: []domain.RegionSpec{
			exampleRegion(0, 4),
			exampleRegion(4, 8),
			exampleRegion(8, 12),
		},
	}
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, http.StatusOK, req)
}

func exampleRegion(lower, upper int) domain.RegionSpec {
	return domain.RegionSpec{
		Lower:     lower,
		Upper:     upper,
		Start:     domain.Window{First: lower, Last: lower},
		End:       domain.Window{First: upper, Last: upper},
		MinPeriod: 4,
		MaxPeriod: 4,
		Fade:      0,
		Context:   2,
	}
}

func monoWAV(rate int, samples []int16) []byte {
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
	u32(out[24:], uint32(rate))
	u32(out[28:], uint32(rate*2))
	u16(out[32:], 2)
	u16(out[34:], 16)
	copy(out[36:], "data")
	u32(out[40:], uint32(len(data)))
	copy(out[44:], data)
	return out
}
