package domain

import "fmt"

type Choice struct {
	Span             Range
	Quality          Quality
	Evaluated        int
	DeviceFrames     int `json:"DeviceFrames,omitempty"`
	DeviceFrameCount int `json:"DeviceFrameCount,omitempty"`
	OutputFrames     int `json:"OutputFrames,omitempty"`
}

func selectLoop(s Signal, r Request) (Choice, error) {
	device, deviceErr := r.deviceSettings()
	if deviceErr != nil {
		return Choice{}, deviceErr
	}

	var best Choice
	var sourceCandidates, convertible, withinBudget int
	var minimumOverBudget int

	for a := r.Start.First; a <= r.Start.Last; a++ {
		for b := r.End.First; b <= r.End.Last; b++ {
			p, ok := candidate(a, b, r)
			if !ok {
				continue
			}
			sourceCandidates++

			deviceFrames := 0
			if device.enabled {
				frames, exact := deviceFramesFor(p.Frames, s.Format.Rate)
				if !exact {
					continue
				}
				convertible++
				if frames > device.budget {
					if minimumOverBudget == 0 || frames < minimumOverBudget {
						minimumOverBudget = frames
					}
					continue
				}
				withinBudget++
				deviceFrames = frames
			}

			q := evaluate(s, p, r)
			if best.Evaluated == 0 || q.Score < best.Quality.Score {
				best.Span, best.Quality = p, q
				best.DeviceFrames = deviceFrames
				best.DeviceFrameCount = deviceFrames
				best.OutputFrames = deviceFrames
			}
			best.Evaluated++
		}
	}
	if best.Evaluated == 0 {
		if device.enabled {
			switch {
			case sourceCandidates == 0:
				return best, fmt.Errorf("no candidate fits the requested period and context")
			case convertible == 0:
				return best, fmt.Errorf("no device seam converts to a positive integer %d kHz frame count", DeviceRate/1000)
			case withinBudget == 0:
				return best, fmt.Errorf("device frame budget %d is too small; the shortest exact seam needs %d frames", device.budget, minimumOverBudget)
			}
		}
		return best, fmt.Errorf("no candidate fits the requested period and context")
	}
	return best, nil
}
