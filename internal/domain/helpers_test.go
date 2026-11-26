package domain

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

func unzipArtifact(t *testing.T, artifact []byte) (Edit, []byte) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(artifact), int64(len(artifact)))
	if err != nil {
		t.Fatal(err)
	}
	var meta Edit
	var wav []byte
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch f.Name {
		case "edit.json":
			if err := json.Unmarshal(data, &meta); err != nil {
				t.Fatal(err)
			}
		case "period.wav":
			wav = data
		}
	}
	return meta, wav
}

func mustDecodeWAV(t *testing.T, data []byte) Signal {
	t.Helper()
	s, err := decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
