package domain

import (
	"fmt"
	"math"
)

// 保护模式核心：
//   - 音效师在源中标记一段连续帧 [ProtectedFirst, ProtectedLast]（帧号按模源帧数
//     解释，可跨回绕点），成品中这些帧必须按原顺序各出现一次、逐样保持 PCM 码值、
//     相邻帧仍相邻（成品相邻关系按环检查，可跨成品回绕点）。
//   - 交叠帧每声道共用同一个混合权重 w：头侧首帧为 0、末帧为 1，单调不减且
//     单帧增量不超过 WeightStep。
//   - 整圈逐声道检查舍入前的相邻 PCM 码值差（含末接首），不得超过 DiffCap。
//   - 保护模式关闭归峰（增益恒为 1），交叠至少两帧。

const weightEps = 1e-9

func (p Protection) on(frame, n int) bool {
	f, l := p.ProtectedFirst%n, p.ProtectedLast%n
	if f <= l {
		return frame >= f && frame <= l
	}
	return frame >= f || frame <= l
}

func (p Protection) count(n int) int {
	f, l := p.ProtectedFirst%n, p.ProtectedLast%n
	if f <= l {
		return l - f + 1
	}
	return n - f + l + 1
}

func (p Protection) frames(n int) []int {
	out := make([]int, p.count(n))
	for k := range out {
		out[k] = (p.ProtectedFirst + k) % n
	}
	return out
}

// protectPlan 描述一个候选区间下保护模式的可行解。
type protectPlan struct {
	weights []float64 // 长度等于 Fade，作用于 splice 的交叠段
	// 受保护源帧 -> 成品帧号
	outputOf map[int]int
	// 成品中受保护帧（按源段顺序）及其源帧号
	outFrames []int
	srcFrames []int
}

// solveProtection 判定某候选区间在保护模式下是否可行，并求出权重与帧位置。
func solveProtection(s Signal, r Range, req Request) (*protectPlan, error) {
	p := *req.Protection
	n := s.Size
	fade := req.Fade
	if fade < 2 {
		return nil, fmt.Errorf("protection requires a crossfade of at least two frames")
	}
	// 受保护段必须完整落在选定区间 [Start, End) 内，且每帧都要在成品中出现。
	// 源区间 [Start, Start+Fade) 仅作为交叠头侧，不产生独立成品帧；落在该处的
	// 受保护帧只能通过头侧交叠槽出现，由下方槽位映射处理，其余越界一律拒绝。
	for _, f := range p.frames(n) {
		if f < r.Start || f >= r.End {
			return nil, fmt.Errorf("protected frame %d lies outside the selected span [%d,%d)", f, r.Start, r.End)
		}
	}

	mid := r.Frames - fade // 交叠段在成品中的起始帧
	head0, tail0 := r.Start, r.End-fade

	headSlot := make([]int, fade)
	tailSlot := make([]int, fade)
	for i := range fade {
		headSlot[i] = head0 + i
		tailSlot[i] = tail0 + i
	}

	// 同一输出帧不得同时承接两侧的受保护帧；受保护的交叠帧把该槽位权重钉死：
	// 尾侧帧要原样出现必须 w=0，头侧帧要原样出现必须 w=1。
	forced := make([]int, fade) // -1 自由；0 钉为纯尾侧；1 钉为纯头侧
	for i := range fade {
		h, t := p.on(headSlot[i], n), p.on(tailSlot[i], n)
		if h && t {
			return nil, fmt.Errorf("protected frames from both sides occupy overlap slot %d (source %d and %d)", i, tailSlot[i], headSlot[i])
		}
		switch {
		case t:
			forced[i] = 0
		case h:
			forced[i] = 1
		default:
			forced[i] = -1
		}
	}
	// 头侧首槽权重必须为 0、末槽必须为 1（边界规则）。若受保护钉死与边界相反，
	// 仅当该槽头/尾两侧码值逐声道相同时两端要求才等价相容（权重不影响码值），
	// 否则无解。
	for i, boundary := range map[int]int{0: 0, fade - 1: 1} {
		switch forced[i] {
		case -1:
			forced[i] = boundary
		case boundary:
			// 与边界一致。
		default:
			for c := range s.Format.Channels {
				if s.code(headSlot[i], c) != s.code(tailSlot[i], c) {
					return nil, fmt.Errorf("protected frame at boundary overlap slot %d conflicts with the required crossfade endpoint weight", i)
				}
			}
			forced[i] = boundary
		}
	}

	// 受保护源帧在成品中的位置；中段直拷，交叠帧唯一来自其所在侧。
	outputOf := make(map[int]int)
	addOut := func(src, out int) error {
		if prev, clash := outputOf[src]; clash {
			return fmt.Errorf("protected source frame %d mapped to outputs %d and %d", src, prev, out)
		}
		outputOf[src] = out
		return nil
	}
	for _, f := range p.frames(n) {
		switch {
		case f >= r.Start+fade && f < tail0: // 中段：源帧 Start+Fade..End-Fade-1 直拷到成品 0..mid-1
			if err := addOut(f, f-(r.Start+fade)); err != nil {
				return nil, err
			}
		case f >= tail0 && f < r.End: // 尾侧交叠槽：尾侧帧 End-Fade+i
			if err := addOut(f, mid+(f-tail0)); err != nil {
				return nil, err
			}
		default: // 头侧交叠槽：头侧帧 Start+i（含 [Start,Start+Fade)）
			if err := addOut(f, mid+(f-r.Start)); err != nil {
				return nil, err
			}
		}
	}

	// 受保护段在源中连续，成品中相邻帧仍须相邻。除源段自身跨源回绕点的那一对外，
	// 成品帧号必须严格连续；做不到（例如保护段跨越头侧交叠区到中段的折叠边界）
	// 则该候选几何不可行。
	frames := p.frames(n)
	wrapPair := p.ProtectedFirst%n > p.ProtectedLast%n
	for k := 0; k+1 < len(frames); k++ {
		a, b := outputOf[frames[k]], outputOf[frames[k+1]]
		if wrapPair && k == len(frames)-2 {
			if (a+1)%r.Frames != b {
				return nil, fmt.Errorf("protected segment cannot stay adjacent across the loop point in this span")
			}
			continue
		}
		if a+1 != b {
			return nil, fmt.Errorf("protected source frames %d and %d cannot remain adjacent in the output for this span", frames[k], frames[k+1])
		}
	}

	weights, err := solveWeights(s, r, req, forced)
	if err != nil {
		return nil, err
	}

	plan := &protectPlan{weights: weights, outputOf: outputOf}
	plan.srcFrames = p.frames(n)
	plan.outFrames = make([]int, len(plan.srcFrames))
	for k, f := range plan.srcFrames {
		plan.outFrames[k] = outputOf[f]
	}
	return plan, nil
}

// code 返回某源帧某声道的 PCM16 整数码值。
func code(s Signal, frame, ch int) float64 {
	return float64(s.code(frame, ch))
}

// solveWeights 在固定槽位、单调、单帧增量与整圈相邻码值差约束下求权重序列。
// 先用一元（与固定帧相邻）和单调/步长约束把每槽收紧到初始盒域，再用带前向
// 弧相容传播的回溯（MAC）沿链求解；凸约束链上自由槽只在区间下端、上端分支即可，
// 钉死槽为固定值。较小交叠另用细网格枚举兜底，保证与独立穷举判定一致。
func solveWeights(s Signal, r Range, req Request, forced []int) ([]float64, error) {
	p := *req.Protection
	fade := req.Fade
	ch := s.Format.Channels
	mid := r.Frames - fade
	head0, tail0 := r.Start, r.End-fade
	capv := float64(p.DiffCap)

	lo := make([]float64, fade)
	hi := make([]float64, fade)
	for i := range fade {
		lo[i], hi[i] = 0, 1
		if forced[i] == 0 {
			lo[i], hi[i] = 0, 0
		} else if forced[i] == 1 {
			lo[i], hi[i] = 1, 1
		}
	}

	tailV := func(i, c int) float64 { return code(s, tail0+i, c) }
	headV := func(i, c int) float64 { return code(s, head0+i, c) }
	fixedCode := func(out, c int) float64 { return code(s, r.Start+fade+out, c) }

	// 与权重无关的相邻对（中段内部）先验。
	for out := 0; out+1 < mid; out++ {
		for c := range ch {
			if math.Abs(fixedCode(out+1, c)-fixedCode(out, c)) > capv+weightEps {
				return nil, fmt.Errorf("adjacent code difference exceeds cap %d at fixed frames %d->%d channel %d", p.DiffCap, out, out+1, c)
			}
		}
	}

	// band 求满足 |gamma + k*x| <= capv 的 x 区间。
	band := func(gamma, k float64) (float64, float64) {
		u := (-capv - gamma) / k
		v := (capv - gamma) / k
		return min(u, v), max(u, v)
	}
	tighten := func(i int, l, h float64) {
		lo[i] = max(lo[i], max(0, l))
		hi[i] = min(hi[i], min(1, h))
	}

	step := p.WeightStep
	// 单调/步长与一元相邻差（交叠槽接固定帧）反复收紧到不动点。
	for iter := 0; iter < 4*fade+16; iter++ {
		changed := false
		snapLo, snapHi := append([]float64(nil), lo...), append([]float64(nil), hi...)
		for i := 0; i+1 < fade; i++ {
			tighten(i+1, lo[i], hi[i]+step)
			tighten(i, lo[i+1]-step, hi[i+1])
		}
		for out := mid; out < r.Frames; out++ {
			i := out - mid
			prev := out - 1
			nxt := (out + 1) % r.Frames
			for c := range ch {
				beta := headV(i, c) - tailV(i, c)
				// 与前一固定帧（中段末帧）相邻：仅 i==0 时 prev 为固定帧。
				if i == 0 {
					gamma := tailV(0, c) - fixedCode(prev, c)
					if math.Abs(beta) > weightEps {
						l, h := band(gamma, beta)
						tighten(0, l, h)
					}
				}
				// 与后一固定帧相邻：末槽接成品首帧（回绕）。
				if i == fade-1 {
					alpha := headV(i, c) - tailV(i, c)
					gamma := fixedCode(nxt, c) - tailV(i, c)
					if math.Abs(alpha) > weightEps {
						l, h := band(gamma, -alpha)
						tighten(i, l, h)
					}
				}
			}
		}
		for i := range fade {
			if math.Abs(lo[i]-snapLo[i]) > weightEps || math.Abs(hi[i]-snapHi[i]) > weightEps {
				changed = true
			}
			if lo[i] > hi[i]+weightEps {
				return nil, fmt.Errorf("no weight sequence satisfies the step and difference limits at overlap frame %d", i)
			}
		}
		if !changed {
			break
		}
	}
	for i := range fade {
		if lo[i] > hi[i]+weightEps {
			return nil, fmt.Errorf("weight constraints do not converge at overlap frame %d", i)
		}
	}
	// 钉死点是权威约束。
	for i := range fade {
		switch forced[i] {
		case 0:
			lo[i], hi[i] = 0, 0
		case 1:
			lo[i], hi[i] = 1, 1
		}
	}

	// projectGivenPrev 在固定前一槽区间 [plo,phi] 时求当前槽 i 的可行区间。
	projectGivenPrev := func(i int, plo, phi, dl, dh float64) (float64, float64, bool) {
		l, h := dl, dh
		l = max(l, plo)      // 单调不减
		h = min(h, phi+step) // 单帧增量上限
		for c := range ch {
			alpha := headV(i-1, c) - tailV(i-1, c)
			beta := headV(i, c) - tailV(i, c)
			gamma := tailV(i, c) - tailV(i-1, c)
			if math.Abs(beta) <= weightEps {
				continue
			}
			bl0, bh0 := band(gamma+alpha*plo, beta)
			bl1, bh1 := band(gamma+alpha*phi, beta)
			l = max(l, min(bl0, bl1))
			h = min(h, max(bh0, bh1))
		}
		return l, h, l <= h+weightEps
	}

	nodeBudget := 400000
	if fade > 24 {
		nodeBudget = 40000
	}
	nodes := 0

	// 回溯求解，result 在成功时承接完整权重序列。
	var result []float64
	var solve func(i int, dlo, dhi, acc []float64) bool
	solve = func(i int, dlo, dhi, acc []float64) bool {
		if i == fade {
			if verifyWeights(s, r, req, acc) == nil && verifyForced(acc, forced) == nil {
				result = append([]float64(nil), acc...)
				return true
			}
			return false
		}
		nodes++
		if nodes > nodeBudget {
			return false
		}
		var choices []float64
		if forced[i] == 0 {
			choices = []float64{0}
		} else if forced[i] == 1 {
			choices = []float64{1}
		} else {
			choices = []float64{clampWeight(dlo[i]), clampWeight(dhi[i])}
			if math.Abs(choices[1]-choices[0]) <= weightEps {
				choices = choices[:1]
			}
		}
		for _, w := range choices {
			if w < dlo[i]-weightEps || w > dhi[i]+weightEps {
				continue
			}
			nlo := append([]float64(nil), dlo...)
			nhi := append([]float64(nil), dhi...)
			nlo[i], nhi[i] = w, w
			ok := true
			for j := i + 1; j < fade; j++ {
				l, h, feasible := projectGivenPrev(j, nlo[j-1], nhi[j-1], nlo[j], nhi[j])
				if !feasible {
					ok = false
					break
				}
				nlo[j], nhi[j] = l, h
			}
			if !ok {
				continue
			}
			if solve(i+1, nlo, nhi, append(acc, w)) {
				return true
			}
		}
		return false
	}
	if solve(0, append([]float64(nil), lo...), append([]float64(nil), hi...), nil) {
		return result, nil
	}

	// 网格兜底：仅用于较小交叠，按细网格枚举，保证与独立穷举判定一致。
	if fade <= 6 {
		grid := 0.25
		if grid > step {
			grid = step
		}
		var dfs func(i int, cur []float64) bool
		dfs = func(i int, cur []float64) bool {
			if i == fade {
				if verifyWeights(s, r, req, cur) == nil && verifyForced(cur, forced) == nil {
					result = append([]float64(nil), cur...)
					return true
				}
				return false
			}
			pick := func(w float64) bool {
				if i > 0 && (w < cur[i-1]-weightEps || w-cur[i-1] > step+weightEps) {
					return false
				}
				return dfs(i+1, append(cur, w))
			}
			if forced[i] == 0 {
				return pick(0)
			}
			if forced[i] == 1 {
				return pick(1)
			}
			for k := 0; float64(k)*grid <= 1+weightEps; k++ {
				w := math.Round(float64(k)*grid*1e9) / 1e9
				if pick(w) {
					return true
				}
			}
			return false
		}
		if dfs(0, nil) {
			return result, nil
		}
	}
	return nil, fmt.Errorf("no feasible crossfade weight sequence within step and adjacent-difference limits")
}

// verifyForced 确认受保护交叠帧钉死的槽位权重严格为 0（纯尾侧）或 1（纯头侧）。
func verifyForced(ws []float64, forced []int) error {
	for i, pin := range forced {
		switch pin {
		case 0:
			if math.Abs(ws[i]) > weightEps {
				return fmt.Errorf("overlap frame %d must keep pure tail weight zero for its protected frame", i)
			}
		case 1:
			if math.Abs(ws[i]-1) > weightEps {
				return fmt.Errorf("overlap frame %d must keep pure head weight one for its protected frame", i)
			}
		}
	}
	return nil
}

func clampWeight(w float64) float64 {
	if w < weightEps {
		return 0
	}
	if w > 1-weightEps {
		return 1
	}
	return w
}

// verifyWeights 对一个具体权重序列做全部硬性规则的完整复核（舍入前码值域）。
func verifyWeights(s Signal, r Range, req Request, ws []float64) error {
	p := *req.Protection
	fade := req.Fade
	ch := s.Format.Channels
	mid := r.Frames - fade
	if len(ws) != fade || math.Abs(ws[0]) > weightEps || math.Abs(ws[fade-1]-1) > weightEps {
		return fmt.Errorf("crossfade weights must start at zero and end at one")
	}
	for i := 1; i < fade; i++ {
		if ws[i] < ws[i-1]-weightEps {
			return fmt.Errorf("crossfade weight decreases at frame %d", i)
		}
		if ws[i]-ws[i-1] > p.WeightStep+weightEps {
			return fmt.Errorf("weight increment at frame %d exceeds the per-frame limit", i)
		}
	}
	frameCode := func(out, c int) float64 {
		if out < mid {
			return code(s, r.Start+fade+out, c)
		}
		i := out - mid
		return (1-ws[i])*code(s, r.End-fade+i, c) + ws[i]*code(s, r.Start+i, c)
	}
	capv := float64(p.DiffCap)
	for c := range ch {
		for out := 0; out < r.Frames; out++ {
			nxt := (out + 1) % r.Frames
			d := math.Abs(frameCode(out, c) - frameCode(nxt, c))
			if d > capv+weightEps {
				return fmt.Errorf("pre-rounding adjacent code difference exceeds cap %d at frames %d->%d channel %d", p.DiffCap, out, nxt, c)
			}
		}
	}
	return nil
}

// verifyProtectedOutput 在量化后的成品上复核受保护帧逐样精确且相邻关系保持。
func verifyProtectedOutput(out Signal, s Signal, plan *protectPlan, req Request) error {
	p := *req.Protection
	n := s.Size
	ch := s.Format.Channels
	for k, src := range plan.srcFrames {
		dst := plan.outFrames[k]
		for c := range ch {
			if s.code(src, c) != out.code(dst, c) {
				return fmt.Errorf("protected source frame %d is not sample-exact at output frame %d channel %d", src, dst, c)
			}
		}
	}
	// 受保护段在源中本就连续；若标记段跨源回绕点，则最后一对相邻帧在成品中
	// 也以“末接首”方式相邻，其余相邻对的成品帧号必须严格连续。
	wrapPair := p.ProtectedFirst%n > p.ProtectedLast%n
	for k := 0; k+1 < len(plan.srcFrames); k++ {
		a, b := plan.outFrames[k], plan.outFrames[k+1]
		if wrapPair && k == len(plan.srcFrames)-2 {
			if (a+1)%out.Size != b {
				return fmt.Errorf("protected wrap adjacency broken between source frames %d and %d", plan.srcFrames[k], plan.srcFrames[k+1])
			}
			continue
		}
		if a+1 != b {
			return fmt.Errorf("protected adjacency broken between source frames %d and %d", plan.srcFrames[k], plan.srcFrames[k+1])
		}
	}
	return nil
}
