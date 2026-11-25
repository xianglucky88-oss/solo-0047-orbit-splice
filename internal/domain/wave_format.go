package domain

import (
	"encoding/binary"
	"fmt"
)

type Format struct{ Rate, Channels int }

func readFormat(src []byte) (Format, error) {
	u16 := binary.LittleEndian.Uint16
	u32 := binary.LittleEndian.Uint32
	f := Format{Rate: int(u32(src[4:8])), Channels: int(u16(src[2:4]))}
	if u16(src[:2]) != 1 || u16(src[14:16]) != 16 || (f.Channels != 1 && f.Channels != 2) || f.Rate < 8000 || f.Rate > 96000 {
		return f, fmt.Errorf("only 8–96 kHz mono/stereo PCM16 is supported")
	}
	if int(u16(src[12:14])) != f.Channels*2 || int(u32(src[8:12])) != f.Rate*f.Channels*2 {
		return f, fmt.Errorf("inconsistent PCM block or byte rate")
	}
	return f, nil
}
