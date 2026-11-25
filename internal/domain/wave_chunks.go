package domain

import (
	"encoding/binary"
	"fmt"
)

type waveChunks struct{ format, data []byte }

func scanChunks(src []byte) (waveChunks, error) {
	var r waveChunks
	for off := 12; off < len(src); {
		if len(src)-off < 8 {
			return r, fmt.Errorf("short chunk header")
		}
		key := string(src[off : off+4])
		n := int64(binary.LittleEndian.Uint32(src[off+4 : off+8]))
		off += 8
		padded := n + (n % 2)
		if padded > int64(len(src)-off) {
			return r, fmt.Errorf("short chunk %q", key)
		}
		data := src[off : off+int(n)]
		switch key {
		case "fmt ":
			if r.format != nil {
				return r, fmt.Errorf("duplicate fmt chunk")
			}
			r.format = data
		case "data":
			if r.data != nil {
				return r, fmt.Errorf("duplicate data chunk")
			}
			r.data = data
		}
		off += int(padded)
	}
	if len(r.format) < 16 || len(r.data) == 0 {
		return r, fmt.Errorf("missing format or PCM data")
	}
	return r, nil
}
