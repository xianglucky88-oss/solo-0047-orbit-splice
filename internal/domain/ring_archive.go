package domain

import (
	"archive/zip"
	"bytes"
)

const RingFilename = "stream.bin"

func packRing(metadata, stream []byte) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	files := []struct {
		name string
		data []byte
	}{
		{"edit.json", metadata},
		{RingFilename, stream},
	}
	for _, file := range files {
		dest, err := zw.CreateHeader(&zip.FileHeader{Name: file.name, Method: zip.Store})
		if err != nil {
			return nil, err
		}
		if _, err = dest.Write(file.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
