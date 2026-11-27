package domain

import (
	"archive/zip"
	"bytes"
)

func pack(metadata, wav []byte) ([]byte, error) {
	return packFiles([]packedFile{{"edit.json", metadata}, {"period.wav", wav}})
}

type packedFile struct {
	name string
	data []byte
}

func packFiles(files []packedFile) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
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
