package domain

import (
	"encoding/binary"
	"fmt"
)

type Signal struct {
	Format Format
	Size   int
	Values []float64
	// Codes 保存每帧每声道的 PCM16 整数码值，与 Values 同序；
	// 保护模式据此做精确的整数码值差与混合权重计算。
	Codes []int16
}

func pcm(data []byte, f Format) (Signal, error) {
	stride := 2 * f.Channels
	frames := len(data) / stride
	if len(data)%stride != 0 || frames < 4 || frames > 480000 {
		return Signal{}, fmt.Errorf("invalid or excessive frame count")
	}
	values := make([]float64, frames*f.Channels)
	codes := make([]int16, frames*f.Channels)
	for i := range values {
		raw := int16(binary.LittleEndian.Uint16(data[2*i : 2*i+2]))
		codes[i] = raw
		values[i] = float64(raw) / 32768
	}
	return Signal{f, frames, values, codes}, nil
}
func (s Signal) at(frame, channel int) float64 { return s.Values[frame*s.Format.Channels+channel] }
func (s Signal) code(frame, channel int) int   { return int(s.Codes[frame*s.Format.Channels+channel]) }
