package domain

import "encoding/binary"

func encode(s Signal) []byte {
	pcm := make([]int16, len(s.Values))
	for i, v := range s.Values {
		pcm[i] = toPCM(v)
	}
	return encodePCM16(s.Format, pcm)
}

// encodePCM16 packs already-quantized signed samples into a PCM16 WAV.
func encodePCM16(f Format, pcm []int16) []byte {
	out := make([]byte, 44+2*len(pcm))
	u32, u16 := binary.LittleEndian.PutUint32, binary.LittleEndian.PutUint16
	copy(out, "RIFF")
	u32(out[4:], uint32(len(out)-8))
	copy(out[8:], "WAVEfmt ")
	u32(out[16:], 16)
	u16(out[20:], 1)
	u16(out[22:], uint16(f.Channels))
	u32(out[24:], uint32(f.Rate))
	u32(out[28:], uint32(f.Rate*f.Channels*2))
	u16(out[32:], uint16(f.Channels*2))
	u16(out[34:], 16)
	copy(out[36:], "data")
	u32(out[40:], uint32(2*len(pcm)))
	for i, v := range pcm {
		u16(out[44+2*i:], uint16(v))
	}
	return out
}
