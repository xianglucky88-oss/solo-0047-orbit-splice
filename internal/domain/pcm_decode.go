package domain

import (
	"encoding/binary"
	"fmt"
)

type Signal struct {
	Format Format
	Size   int
	Values []float64
}

func pcm(data []byte, f Format) (Signal, error) {
	return pcmMinFrames(data, f, 4)
}

func pcmMinFrames(data []byte, f Format, minimumFrames int) (Signal, error) {
	stride := 2 * f.Channels
	frames := len(data) / stride
	if len(data)%stride != 0 || frames < minimumFrames || frames > 480000 {
		return Signal{}, fmt.Errorf("invalid or excessive frame count")
	}
	values := make([]float64, frames*f.Channels)
	for i := range values {
		values[i] = float64(int16(binary.LittleEndian.Uint16(data[2*i:2*i+2]))) / 32768
	}
	return Signal{f, frames, values}, nil
}
func (s Signal) at(frame, channel int) float64 { return s.Values[frame*s.Format.Channels+channel] }
