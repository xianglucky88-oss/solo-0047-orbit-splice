package domain

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
)

var errPackUnstable = errors.New("selected gains failed final quantization checks")

// IsPackArchive distinguishes variant packs from single-loop masters by the
// ZIP central directory entry names.
func IsPackArchive(data []byte) bool {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, file := range reader.File {
		if file.Name == "variant-0.wav" {
			return true
		}
	}
	return false
}

func packVariantArchive(metadata []byte, choice packChoice, frames [][]int16) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)

	write := func(name string, data []byte) error {
		dest, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return err
		}
		_, err = dest.Write(data)
		return err
	}

	if err := write("edit.json", metadata); err != nil {
		return nil, err
	}
	for i, samples := range frames {
		wav := encodePCM(choice.variants[i].clip.Format, samples)
		if err := write(variantFile(i), wav); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// encodePCM writes a canonical 44-byte PCM16 WAV around already-quantized
// samples, preserving the source rate and channel order.
func encodePCM(format Format, samples []int16) []byte {
	out := make([]byte, 44+2*len(samples))
	u32, u16 := binary.LittleEndian.PutUint32, binary.LittleEndian.PutUint16
	copy(out, "RIFF")
	u32(out[4:], uint32(len(out)-8))
	copy(out[8:], "WAVEfmt ")
	u32(out[16:], 16)
	u16(out[20:], 1)
	u16(out[22:], uint16(format.Channels))
	u32(out[24:], uint32(format.Rate))
	u32(out[28:], uint32(format.Rate*format.Channels*2))
	u16(out[32:], uint16(format.Channels*2))
	u16(out[34:], 16)
	copy(out[36:], "data")
	u32(out[40:], uint32(2*len(samples)))
	for i, sample := range samples {
		u16(out[44+2*i:], uint16(sample))
	}
	return out
}
