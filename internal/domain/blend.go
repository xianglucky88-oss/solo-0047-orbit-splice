package domain

func blend(tail, head float64, i, n int) float64 {
	t := float64(i) / float64(n-1)
	return (1-t)*tail + t*head
}
