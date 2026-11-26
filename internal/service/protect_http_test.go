package service

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// workedWAVBase64 构造 8kHz 单声道 12 帧 PCM16，仅第 9/10/11 帧为 1000/-400/1700。
func workedWAVBase64(t *testing.T) string {
	t.Helper()
	codes := []int16{0, 0, 0, 0, 0, 0, 0, 0, 0, 1000, -400, 1700}
	data := make([]byte, 2*len(codes))
	for i, v := range codes {
		binary.LittleEndian.PutUint16(data[2*i:], uint16(v))
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint32(8000))
	binary.Write(&b, binary.LittleEndian, uint32(8000*2))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func buildRequest(t *testing.T, cap int) string {
	t.Helper()
	return `{
	  "WAV": "` + workedWAVBase64(t) + `",
	  "Start": {"First": 0, "Last": 0},
	  "End": {"First": 11, "Last": 12},
	  "MinPeriod": 7, "MaxPeriod": 8, "Fade": 4, "Context": 2,
	  "TargetPeak": 0,
	  "Protection": {"ProtectedFirst": 9, "ProtectedLast": 9, "WeightStep": 0.75, "DiffCap": ` +
		strconv.Itoa(cap) + `}
	}`
}

func postBuild(t *testing.T, srv *httptest.Server, body string) (*http.Response, []byte) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/v1/build", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, raw
}

func TestBuildProtectionEndToEnd(t *testing.T) {
	srv := httptest.NewServer(New(t.TempDir()).Handler())
	defer srv.Close()

	resp, raw := postBuild(t, srv, buildRequest(t, 1100))
	if resp.StatusCode != 201 && resp.StatusCode != 200 {
		t.Fatalf("build status %d: %s", resp.StatusCode, raw)
	}
	var receipt struct {
		Artifact string `json:"artifact"`
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	got, err := http.Get(srv.URL + receipt.Artifact)
	if err != nil {
		t.Fatal(err)
	}
	defer got.Body.Close()
	blob, _ := io.ReadAll(got.Body)
	zr, err := zip.NewReader(bytes.NewReader(blob), int64(len(blob)))
	if err != nil {
		t.Fatal(err)
	}
	var edit map[string]any
	var wavCount int
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == "edit.json" {
			_ = json.Unmarshal(data, &edit)
		}
		if f.Name == "period.wav" {
			wavCount++
		}
	}
	if wavCount != 1 {
		t.Fatal("missing period.wav")
	}
	prot, ok := edit["Protection"].(map[string]any)
	if !ok {
		t.Fatalf("edit.json missing Protection report: %v", edit)
	}
	if prot["DiffCap"].(float64) != 1100 {
		t.Fatalf("DiffCap = %v", prot["DiffCap"])
	}
	weights, _ := prot["Weights"].([]any)
	if len(weights) != 4 || weights[0].(float64) != 0 || weights[3].(float64) != 1 {
		t.Fatalf("unexpected weights: %v", weights)
	}
	src, _ := prot["ProtectedSourceFrames"].([]any)
	out, _ := prot["ProtectedOutputFrames"].([]any)
	if len(src) != 1 || src[0].(float64) != 9 || out[0].(float64) != 5 {
		t.Fatalf("protection positions src=%v out=%v", src, out)
	}
	if edit["OriginFrame"].(float64) != 4 {
		t.Fatalf("OriginFrame must be Start+Fade=4, got %v", edit["OriginFrame"])
	}
	if edit["Gain"].(float64) != 1 {
		t.Fatalf("protection mode must keep gain 1, got %v", edit["Gain"])
	}
}

func TestBuildProtectionRejectedAt1099(t *testing.T) {
	srv := httptest.NewServer(New(t.TempDir()).Handler())
	defer srv.Close()
	resp, raw := postBuild(t, srv, buildRequest(t, 1099))
	if resp.StatusCode != 422 {
		t.Fatalf("expected 422, got %d: %s", resp.StatusCode, raw)
	}
}
