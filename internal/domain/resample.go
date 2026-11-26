package domain

import "math"

// resampleDevice converts one periodic source loop to the fixed device rate.
// The input is treated as circular because it is already exactly one loop.
// A zero-phase Kaiser-windowed sinc removes content above the device Nyquist
// boundary without moving the original playback origin.
func resampleDevice(s Signal, frames int) Signal {
	if s.Format.Rate == DeviceRate {
		out := Signal{Format: s.Format, Size: frames}
		out.Values = append([]float64(nil), s.Values...)
		return out
	}

	channels := s.Format.Channels
	out := Signal{Format: Format{Rate: DeviceRate, Channels: channels}, Size: frames, Values: make([]float64, frames*channels)}
	halfWidth := max(48, (s.Format.Rate+999)/1000)
	beta := 9.0
	besselBeta := modifiedBesselI0(beta)
	cutoff := float64(DeviceRate) / (2.0 * float64(s.Format.Rate))
	cache := make(map[int][]float64, 64)

	for j := range frames {
		numerator := int64(j) * int64(s.Format.Rate)
		center := int(numerator / DeviceRate)
		remainder := int(numerator % DeviceRate)
		weights := cache[remainder]
		if weights == nil {
			frac := float64(remainder) / float64(DeviceRate)
			weights = make([]float64, 2*halfWidth)
			var sum float64
			for t := range weights {
				k := t - halfWidth + 1
				distance := float64(k) - frac
				w := 2 * cutoff * sinc(2*cutoff*distance) * kaiserWindow(distance, halfWidth, beta, besselBeta)
				weights[t] = w
				sum += w
			}
			// Normalizing controls finite-window DC error, especially when
			// the loop is shorter than the filter support.
			for t := range weights {
				weights[t] /= sum
			}
			cache[remainder] = weights
		}

		var sums [2]float64
		for t, weight := range weights {
			frame := (center - halfWidth + 1 + t) % s.Size
			if frame < 0 {
				frame += s.Size
			}
			base := frame * channels
			for c := range channels {
				sums[c] += weight * s.Values[base+c]
			}
		}
		base := j * channels
		for c := range channels {
			out.Values[base+c] = sums[c]
		}
	}
	return out
}

func sinc(x float64) float64 {
	if math.Abs(x) < 1e-12 {
		return 1
	}
	y := math.Pi * x
	return math.Sin(y) / y
}

func kaiserWindow(distance float64, halfWidth int, beta, besselBeta float64) float64 {
	x := math.Abs(distance)
	if x >= float64(halfWidth) {
		return 0
	}
	r := 1 - (x/float64(halfWidth))*(x/float64(halfWidth))
	return modifiedBesselI0(beta*math.Sqrt(max(0, r))) / besselBeta
}

func modifiedBesselI0(x float64) float64 {
	halfSquared := x * x / 4
	term := 1.0
	sum := 1.0
	for k := 1; k <= 64; k++ {
		term *= halfSquared / float64(k*k)
		sum += term
		if math.Abs(term) <= 1e-16*math.Abs(sum) {
			break
		}
	}
	return sum
}
