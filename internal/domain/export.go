package domain

import "encoding/json"

const Filename = "loop-master.zip"

func Build(r Request) ([]byte, error) {
	source, err := decode(r.WAV)
	if err != nil {
		return nil, err
	}
	if err := validate(r, source.Size); err != nil {
		return nil, err
	}
	device, err := r.deviceSettings()
	if err != nil {
		return nil, err
	}
	if device.enabled && source.Format.Rate < DeviceRate {
		return nil, deviceRateError(source.Format.Rate)
	}
	chosen, err := selectLoop(source, r)
	if err != nil {
		return nil, err
	}
	period := splice(source, chosen.Span, r.Fade)
	if device.enabled {
		period = resampleDevice(period, chosen.DeviceFrames)
	}
	gain := normalize(period, r.TargetPeak)
	period = quantized(period)
	metadata, err := json.MarshalIndent(describe(source, period, r, chosen, gain), "", "  ")
	if err != nil {
		return nil, err
	}
	return pack(metadata, encode(period))
}
