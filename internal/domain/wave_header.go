package domain

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

func riff(data []byte) error {
	if len(data) < 12 || !bytes.Equal(data[:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WAVE")) {
		return fmt.Errorf("expected RIFF/WAVE")
	}
	if uint64(binary.LittleEndian.Uint32(data[4:8]))+8 != uint64(len(data)) {
		return fmt.Errorf("RIFF size mismatch")
	}
	return nil
}
