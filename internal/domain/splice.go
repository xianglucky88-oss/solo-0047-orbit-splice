package domain

func splice(s Signal, r Range, fade int) Signal {
	c := s.Format.Channels
	out := Signal{s.Format, r.Frames, make([]float64, r.Frames*c)}
	copy(out.Values, s.Values[(r.Start+fade)*c:(r.End-fade)*c])
	offset := r.Frames - fade
	for i := range fade {
		for ch := range c {
			out.Values[(offset+i)*c+ch] = blend(s.at(r.End-fade+i, ch), s.at(r.Start+i, ch), i, fade)
		}
	}
	return out
}
