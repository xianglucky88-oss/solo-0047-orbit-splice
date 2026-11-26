package domain

import (
	"encoding/json"
	"math"
	"testing"
)

func exampleWAV() []byte {
	// 8 kHz 单声道共 12 帧；仅第 9、10、11 帧为 1000、-400、1700，其余为 0。
	s := Signal{Format: Format{Rate: 8000, Channels: 1}, Size: 12}
	s.Values = make([]float64, 12)
	s.Codes = make([]int16, 12)
	raw := []int16{0, 0, 0, 0, 0, 0, 0, 0, 0, 1000, -400, 1700}
	for i, v := range raw {
		s.Codes[i] = v
		s.Values[i] = float64(v) / 32768
	}
	return encode(s)
}

func exampleRequest(cap int) Request {
	return Request{
		WAV:       exampleWAV(),
		Start:     Window{0, 0},
		End:       Window{11, 12},
		MinPeriod: 7,
		MaxPeriod: 8,
		Fade:      4,
		Context:   2,
		Protection: &Protection{
			ProtectedFirst: 9,
			ProtectedLast:  9,
			WeightStep:     0.75,
			DiffCap:        cap,
		},
	}
}

func pcm16(out Signal) []int {
	codes := make([]int, out.Size)
	for i := range codes {
		codes[i] = out.code(i, 0)
	}
	return codes
}

func TestProtectionExampleCap1100(t *testing.T) {
	artifact, err := Build(exampleRequest(1100))
	if err != nil {
		t.Fatalf("expected success at cap 1100, got: %v", err)
	}
	meta, wav := unzipArtifact(t, artifact)
	if got := meta.Selected.Span.End; got != 12 {
		t.Fatalf("expected endpoint 12, got %d", got)
	}
	if meta.OriginFrame != 4 {
		t.Fatalf("WAV must start at Start+Fade = 4, got %d", meta.OriginFrame)
	}
	out := mustDecodeWAV(t, wav)
	want := []int{0, 0, 0, 0, 0, 1000, -100, 0}
	if got := pcm16(out); !equalInts(got, want) {
		t.Fatalf("output codes = %v, want %v", got, want)
	}
	// 受保护帧（源帧 9）逐样精确，落在成品第 5 帧。
	if !equalInts(meta.Protection.ProtectedSourceFrames, []int{9}) ||
		!equalInts(meta.Protection.ProtectedOutputFrames, []int{5}) {
		t.Fatalf("unexpected protection positions: %+v", meta.Protection)
	}
	gotW := meta.Protection.Weights
	wantW := []float64{0, 0, 0.75, 1}
	for i := range wantW {
		if math.Abs(gotW[i]-wantW[i]) > 1e-9 {
			t.Fatalf("weights = %v, want %v", gotW, wantW)
		}
	}
	if meta.Gain != 1 {
		t.Fatalf("protection mode must disable peak normalization, gain = %v", meta.Gain)
	}
}

func TestProtectionExampleCap1099Rejected(t *testing.T) {
	if _, err := Build(exampleRequest(1099)); err == nil {
		t.Fatal("expected rejection at cap 1099")
	}
}

func TestProtectionRejects(t *testing.T) {
	t.Run("out of span", func(t *testing.T) {
		// 仅考虑终点 11（区间 [0,11)）时，源帧 11 落在区间外。
		r := exampleRequest(1100)
		r.End = Window{11, 11}
		r.Protection.ProtectedFirst = 11
		r.Protection.ProtectedLast = 11
		if _, err := Build(r); err == nil {
			t.Fatal("expected rejection for protected frame outside span")
		}
	})
	t.Run("both sides same slot", func(t *testing.T) {
		// 交叠 4、终点 12：尾侧槽位对应源帧 8..11，头侧对应 0..3。
		// 同时保护源帧 9（尾侧槽 1）与源帧 1（头侧槽 1）会抢占同一输出帧。
		r := exampleRequest(2000)
		r.Protection.ProtectedFirst = 1
		r.Protection.ProtectedLast = 9
		if _, err := Build(r); err == nil {
			t.Fatal("expected rejection for both-side protected overlap slot")
		}
	})
	t.Run("mid and tail protected run stays adjacent and exact", func(t *testing.T) {
		// 受保护段 [7,8]：帧 7 在中段末（输出帧 3），帧 8 在尾侧首槽（输出帧 4，w=0）。
		r := exampleRequest(6000)
		r.Protection.ProtectedFirst = 7
		r.Protection.ProtectedLast = 8
		artifact, err := Build(r)
		if err != nil {
			t.Fatalf("protection across mid/overlap failed: %v", err)
		}
		meta, outWAV := unzipArtifact(t, artifact)
		out := mustDecodeWAV(t, outWAV)
		if !equalInts(meta.Protection.ProtectedSourceFrames, []int{7, 8}) {
			t.Fatalf("source order = %v", meta.Protection.ProtectedSourceFrames)
		}
		pos := meta.Protection.ProtectedOutputFrames
		if !equalInts(pos, []int{3, 4}) || pos[0]+1 != pos[1] {
			t.Fatalf("protected positions not adjacent: %v", pos)
		}
		source := mustDecodeWAV(t, exampleWAV())
		for k, src := range meta.Protection.ProtectedSourceFrames {
			if out.code(pos[k], 0) != source.code(src, 0) {
				t.Fatalf("protected frame %d not sample-exact", src)
			}
		}
	})
	t.Run("head-side protected run stays adjacent and exact", func(t *testing.T) {
		// 头侧交叠连续段 [1,2]：成品槽位 5、6，权重钉为 1（纯头侧）。
		// 头侧槽 1 钉 w=1 要求从 w0=0 一步到位，故放宽单步增量到 1。
		r := exampleRequest(6000)
		r.Protection.WeightStep = 1
		r.Protection.ProtectedFirst = 1
		r.Protection.ProtectedLast = 2
		artifact, err := Build(r)
		if err != nil {
			t.Fatalf("head-side protection failed: %v", err)
		}
		meta, outWAV := unzipArtifact(t, artifact)
		out := mustDecodeWAV(t, outWAV)
		if !equalInts(meta.Protection.ProtectedSourceFrames, []int{1, 2}) {
			t.Fatalf("source order = %v", meta.Protection.ProtectedSourceFrames)
		}
		pos := meta.Protection.ProtectedOutputFrames
		if !equalInts(pos, []int{5, 6}) || pos[0]+1 != pos[1] {
			t.Fatalf("head-side positions not adjacent: %v", pos)
		}
		source := mustDecodeWAV(t, exampleWAV())
		for k, src := range meta.Protection.ProtectedSourceFrames {
			if out.code(pos[k], 0) != source.code(src, 0) {
				t.Fatalf("protected frame %d not sample-exact", src)
			}
		}
	})
	t.Run("wrap marker claiming one slot from both sides is rejected", func(t *testing.T) {
		// 标记 [11,3] 同时把尾侧末槽帧 11 与头侧末槽帧 3 钉到同一输出槽，
		// 两侧保护帧抢占同一输出帧，按规则拒绝并说明原因。
		sig := mustDecodeWAV(t, exampleWAV())
		sig.Codes[3] = sig.Codes[11]
		sig.Values[3] = float64(sig.Codes[3]) / 32768
		wav := encode(sig)
		r := exampleRequest(6000)
		r.WAV = wav
		r.Protection.ProtectedFirst = 11
		r.Protection.ProtectedLast = 3
		if _, err := Build(r); err == nil {
			t.Fatal("expected rejection when two sides claim the same overlap output frame")
		}
	})
	t.Run("step cannot finish", func(t *testing.T) {
		// 终点 11 时受保护的尾侧帧钉死 w2=0，而末帧 w3=1，单步增量 1 > 0.75。
		r := exampleRequest(5000)
		r.End = Window{11, 11}
		if _, err := Build(r); err == nil {
			t.Fatal("expected rejection when weights cannot finish within step limit")
		}
	})
}

func TestProtectionMetadataShape(t *testing.T) {
	artifact, err := Build(exampleRequest(1100))
	if err != nil {
		t.Fatal(err)
	}
	meta, _ := unzipArtifact(t, artifact)
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	var anyMap map[string]any
	if err := json.Unmarshal(raw, &anyMap); err != nil {
		t.Fatal(err)
	}
	prot, ok := anyMap["Protection"].(map[string]any)
	if !ok {
		t.Fatal("edit.json must carry a Protection report")
	}
	if _, ok := prot["Weights"].([]any); !ok {
		t.Fatal("protection report must list actual weights")
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
