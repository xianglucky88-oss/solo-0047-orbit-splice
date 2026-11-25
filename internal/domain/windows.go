package domain

func widthsOK(w Window) bool              { return w.First >= 0 && w.Last >= w.First && w.Last-w.First < 128 }
func startWindow(w Window, n, k int) bool { return widthsOK(w) && w.Last <= n-k }
func endWindow(w Window, n, k int) bool   { return widthsOK(w) && w.First >= k && w.Last <= n }
