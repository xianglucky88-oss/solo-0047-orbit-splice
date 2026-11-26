package domain

import (
	"math"
	"math/rand"
	"testing"
)

// 用细网格穷举权重序列，独立判定固定区间下保护约束是否可行（只用于中段保护，
// 不涉及交叠钉死点），与求解器结果做单向一致性校验。
func bruteFeasible(s Signal, r Range, req Request, q float64) bool {
	fade := req.Fade
	ch := s.Format.Channels
	mid := r.Frames - fade
	tail0, head0 := r.End-fade, r.Start
	capv := float64(req.Protection.DiffCap)
	frameCode := func(ws []float64, out, c int) float64 {
		if out < mid {
			return float64(s.code(r.Start+fade+out, c))
		}
		i := out - mid
		return (1-ws[i])*float64(s.code(tail0+i, c)) + ws[i]*float64(s.code(head0+i, c))
	}
	gridVals := func() []float64 {
		out := []float64{}
		for k := 0; float64(k)*q <= 1+weightEps; k++ {
			out = append(out, math.Round(float64(k)*q*1e9)/1e9)
		}
		return out
	}
	vals := gridVals()
	step := req.Protection.WeightStep
	ok := false
	var dfs func(i int, ws []float64)
	dfs = func(i int, ws []float64) {
		if ok {
			return
		}
		if i == fade {
			for c := range ch {
				for out := 0; out < r.Frames; out++ {
					if math.Abs(frameCode(ws, out, c)-frameCode(ws, (out+1)%r.Frames, c)) > capv+weightEps {
						return
					}
				}
			}
			ok = true
			return
		}
		for _, w := range vals {
			if i == 0 {
				if w != 0 {
					continue
				}
			} else if i == fade-1 {
				if w != 1 {
					continue
				}
			}
			if i > 0 && (w < ws[i-1]-weightEps || w-ws[i-1] > step+weightEps) {
				continue
			}
			dfs(i+1, append(ws, w))
		}
	}
	dfs(0, nil)
	return ok
}

func TestProtectionSolverMatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	const trials = 1000
	for trial := 0; trial < trials; trial++ {
		n := 10 + rng.Intn(5) // 10..14 帧
		fade := 2 + rng.Intn(3)
		s := Signal{Format: Format{Rate: 8000, Channels: 1}, Size: n}
		s.Values = make([]float64, n)
		s.Codes = make([]int16, n)
		for i := range s.Codes {
			v := int16(rng.Intn(4001) - 2000)
			s.Codes[i] = v
			s.Values[i] = float64(v) / 32768
		}
		r := Range{Start: 0, End: n, Frames: n - fade}
		// 保护标记只放在中段（避开交叠钉死），区间 [Start+Fade, End-Fade)。
		lo := fade
		hi := n - fade - 1
		if hi <= lo {
			continue
		}
		pf := lo + rng.Intn(hi-lo+1)
		pl := pf + rng.Intn(hi-pf+1)
		steps := []float64{0.25, 0.5, 0.75, 1}
		req := Request{
			Fade:    fade,
			Context: 2,
			Protection: &Protection{
				ProtectedFirst: pf,
				ProtectedLast:  pl,
				WeightStep:     steps[rng.Intn(len(steps))],
				DiffCap:        200 + rng.Intn(3000),
			},
		}
		gridOK := bruteFeasible(s, r, req, 0.25)
		plan, err := solveProtection(s, r, req)
		solverOK := err == nil
		if gridOK && !solverOK {
			t.Fatalf("trial %d: brute force feasible but solver rejected: %v", trial, err)
		}
		if solverOK {
			if verr := verifyWeights(s, r, req, plan.weights); verr != nil {
				t.Fatalf("trial %d: solver returned invalid weights: %v", trial, verr)
			}
			if verr := verifyProtectedOutput(quantized(spliceWith(s, r, fade, plan.weights)), s, plan, req); verr != nil {
				t.Fatalf("trial %d: protected output invalid: %v", trial, verr)
			}
		}
	}
}

func TestProtectionStereoAndForcedPins(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	const trials = 600
	for trial := 0; trial < trials; trial++ {
		n := 10 + rng.Intn(5)
		fade := 2 + rng.Intn(3)
		ch := 2
		s := Signal{Format: Format{Rate: 8000, Channels: ch}, Size: n}
		s.Values = make([]float64, n*ch)
		s.Codes = make([]int16, n*ch)
		for i := range s.Codes {
			v := int16(rng.Intn(4001) - 2000)
			s.Codes[i] = v
			s.Values[i] = float64(v) / 32768
		}
		r := Range{Start: 0, End: n, Frames: n - fade}
		// 保护标记可落在交叠区以制造钉死点，但避开“两侧同槽”（那是合法拒绝）。
		pf := rng.Intn(n)
		pl := pf + rng.Intn(n-pf)
		req := Request{
			Fade: fade, Context: 2,
			Protection: &Protection{
				ProtectedFirst: pf,
				ProtectedLast:  pl,
				WeightStep:     []float64{0.5, 0.75, 1}[rng.Intn(3)],
				DiffCap:        200 + rng.Intn(4000),
			},
		}
		plan, err := solveProtection(s, r, req)
		if err != nil {
			// 钉死点冲突或约束不可行均允许；只要错误信息非空即可。
			if err.Error() == "" {
				t.Fatalf("trial %d: empty rejection reason", trial)
			}
			continue
		}
		// 接受则必须通过全部硬性复核，且每个交叠帧两声道共用同一权重。
		if verr := verifyWeights(s, r, req, plan.weights); verr != nil {
			t.Fatalf("trial %d: invalid weights: %v", trial, verr)
		}
		out := quantized(spliceWith(s, r, fade, plan.weights))
		if verr := verifyProtectedOutput(out, s, plan, req); verr != nil {
			t.Fatalf("trial %d: protected output invalid: %v", trial, verr)
		}
		if verr := verifyOutputCodes(out, req); verr != nil {
			t.Fatalf("trial %d: quantized output diff invalid: %v", trial, verr)
		}
	}
}
