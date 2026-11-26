package domain

import "encoding/binary"

func encode(s Signal) []byte {
	out := make([]byte, 44+2*len(s.Values))
	u32, u16 := binary.LittleEndian.PutUint32, binary.LittleEndian.PutUint16
	copy(out, "RIFF")
	u32(out[4:], uint32(len(out)-8))
	copy(out[8:], "WAVEfmt ")
	u32(out[16:], 16)
	u16(out[20:], 1)
	u16(out[22:], uint16(s.Format.Channels))
	u32(out[24:], uint32(s.Format.Rate))
	u32(out[28:], uint32(s.Format.Rate*s.Format.Channels*2))
	u16(out[32:], uint16(s.Format.Channels*2))
	u16(out[34:], 16)
	copy(out[36:], "data")
	u32(out[40:], uint32(2*len(s.Values)))
	for i, v := range s.Values {
		if s.Codes != nil {
			u16(out[44+2*i:], uint16(s.Codes[i]))
		} else {
			u16(out[44+2*i:], uint16(toPCM(v)))
		}
	}
	return out
}
