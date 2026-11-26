package domain

func splice(s Signal, r Range, fade int) Signal {
	return spliceWith(s, r, fade, nil)
}

// spliceWith 按给定权重拼接；weights 为 nil 时沿用原线性淡变。
func spliceWith(s Signal, r Range, fade int, weights []float64) Signal {
	c := s.Format.Channels
	out := Signal{Format: s.Format, Size: r.Frames, Values: make([]float64, r.Frames*c)}
	copy(out.Values, s.Values[(r.Start+fade)*c:(r.End-fade)*c])
	offset := r.Frames - fade
	for i := range fade {
		w := -1.0
		if weights != nil {
			w = weights[i]
		}
		for ch := range c {
			tail := s.at(r.End-fade+i, ch)
			head := s.at(r.Start+i, ch)
			if w < 0 {
				out.Values[(offset+i)*c+ch] = blend(tail, head, i, fade)
			} else {
				out.Values[(offset+i)*c+ch] = (1-w)*tail + w*head
			}
		}
	}
	return out
}
