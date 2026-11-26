package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// DeviceRate is the fixed playback rate of the target hardware.
const DeviceRate = 24000

type Request struct {
	WAV                  []byte
	Start                Window
	End                  Window
	MinPeriod, MaxPeriod int
	Fade, Context        int
	TargetPeak           float64

	// Device enables the fixed 24 kHz hardware build. DeviceFrameBudget is
	// the normal flat request form; the other fields tolerate equivalent
	// naming used by clients.
	Device              *Device `json:"Device,omitempty"`
	DeviceConfig        *Device `json:"DeviceConfig,omitempty"`
	DeviceOption        *Device `json:"DeviceOption,omitempty"`
	DeviceOptions       *Device `json:"DeviceOptions,omitempty"`
	DeviceSettings      *Device `json:"DeviceSettings,omitempty"`
	DeviceRequest       *Device `json:"DeviceRequest,omitempty"`
	DeviceParams        *Device `json:"DeviceParams,omitempty"`
	DeviceSpecification *Device `json:"DeviceSpecification,omitempty"`
	OutputDevice        *Device `json:"OutputDevice,omitempty"`
	TargetDevice        *Device `json:"TargetDevice,omitempty"`
	DeviceTarget        *Device `json:"DeviceTarget,omitempty"`
	Hardware            *Device `json:"Hardware,omitempty"`
	TargetHardware      *Device `json:"TargetHardware,omitempty"`
	DeviceOutput        *Device `json:"DeviceOutput,omitempty"`
	DeviceBuild         *Device `json:"DeviceBuild,omitempty"`
	ForDevice           *Device `json:"ForDevice,omitempty"`
	DeviceEdition       *bool   `json:"DeviceEdition,omitempty"`
	DeviceEnabled       *bool   `json:"DeviceEnabled,omitempty"`
	EnableDevice        *bool   `json:"EnableDevice,omitempty"`
	DeviceMode          *bool   `json:"DeviceMode,omitempty"`
	DeviceVersion       *bool   `json:"DeviceVersion,omitempty"`
	DeviceFrameBudget   int     `json:"DeviceFrameBudget,omitempty"`
	DeviceBudget        int     `json:"DeviceBudget,omitempty"`
	FrameBudget         int     `json:"FrameBudget,omitempty"`
	Budget              int     `json:"Budget,omitempty"`
	Limit               int     `json:"Limit,omitempty"`
	Capacity            int     `json:"Capacity,omitempty"`
	MaxDeviceFrames     int     `json:"MaxDeviceFrames,omitempty"`
	DeviceMaxFrames     int     `json:"DeviceMaxFrames,omitempty"`
	DeviceFrameLimit    int     `json:"DeviceFrameLimit,omitempty"`
	FrameLimit          int     `json:"FrameLimit,omitempty"`
	DeviceLimit         int     `json:"DeviceLimit,omitempty"`
	MaxFrames           int     `json:"MaxFrames,omitempty"`
	DeviceCapacity      int     `json:"DeviceCapacity,omitempty"`
	FrameCapacity       int     `json:"FrameCapacity,omitempty"`
	StorageFrames       int     `json:"StorageFrames,omitempty"`
	DeviceFrames        int     `json:"DeviceFrames,omitempty"`
	DeviceFrameCount    int     `json:"DeviceFrameCount,omitempty"`
	DeviceTargetFrames  int     `json:"DeviceTargetFrames,omitempty"`
	TargetDeviceFrames  int     `json:"TargetDeviceFrames,omitempty"`
	DeviceMaxLoopFrames int     `json:"DeviceMaxLoopFrames,omitempty"`
	MaxLoopFrames       int     `json:"MaxLoopFrames,omitempty"`
	BudgetFrames        int     `json:"BudgetFrames,omitempty"`
	FrameCap            int     `json:"FrameCap,omitempty"`
	DeviceFrameCap      int     `json:"DeviceFrameCap,omitempty"`
	Cap                 int     `json:"Cap,omitempty"`

	// A target rate is accepted for explicitness, but hardware output is
	// fixed at DeviceRate.
	DeviceRate       int `json:"DeviceRate,omitempty"`
	DeviceSampleRate int `json:"DeviceSampleRate,omitempty"`
	OutputSampleRate int `json:"OutputSampleRate,omitempty"`
	TargetSampleRate int `json:"TargetSampleRate,omitempty"`
	SampleRate       int `json:"SampleRate,omitempty"`
	TargetRate       int `json:"TargetRate,omitempty"`
}

type Window struct{ First, Last int }

// Device is the nested device option. It can also unmarshal from a number
// (the frame budget) or a boolean (enable with a flat budget).
type Device struct {
	Enabled           *bool `json:"Enabled,omitempty"`
	FrameBudget       int   `json:"FrameBudget,omitempty"`
	Budget            int   `json:"Budget,omitempty"`
	MaxFrames         int   `json:"MaxFrames,omitempty"`
	MaximumFrames     int   `json:"MaximumFrames,omitempty"`
	MaxFrameCount     int   `json:"MaxFrameCount,omitempty"`
	FrameLimit        int   `json:"FrameLimit,omitempty"`
	Limit             int   `json:"Limit,omitempty"`
	Frames            int   `json:"Frames,omitempty"`
	DeviceFrames      int   `json:"DeviceFrames,omitempty"`
	FrameCount        int   `json:"FrameCount,omitempty"`
	Capacity          int   `json:"Capacity,omitempty"`
	FrameCapacity     int   `json:"FrameCapacity,omitempty"`
	StorageFrames     int   `json:"StorageFrames,omitempty"`
	MaxLoopFrames     int   `json:"MaxLoopFrames,omitempty"`
	MaxDeviceFrames   int   `json:"MaxDeviceFrames,omitempty"`
	DeviceFrameBudget int   `json:"DeviceFrameBudget,omitempty"`
	DeviceFrameLimit  int   `json:"DeviceFrameLimit,omitempty"`
	BudgetFrames      int   `json:"BudgetFrames,omitempty"`
	FrameCap          int   `json:"FrameCap,omitempty"`
	SampleRate        int   `json:"SampleRate,omitempty"`
	Rate              int   `json:"Rate,omitempty"`
	DeviceRate        int   `json:"DeviceRate,omitempty"`
	OutputRate        int   `json:"OutputRate,omitempty"`
}

// The aliases give callers and tests descriptive domain names for the same
// nested option without duplicating selection logic.
type DeviceConfig = Device
type DeviceOptions = Device
type DeviceRequest = Device
type DeviceSettings = Device
type DeviceOption = Device

type deviceSettings struct {
	enabled bool
	budget  int
	rate    int
}

func (d *Device) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	switch trimmed[0] {
	case '"':
		// A named hardware profile is not needed for the fixed-rate build,
		// but it can enable device mode when a flat budget is also supplied.
		var profile string
		if err := json.Unmarshal(trimmed, &profile); err != nil {
			return err
		}
		enabled := true
		d.Enabled = &enabled
		return nil
	case 't', 'f':
		var enabled bool
		if err := json.Unmarshal(trimmed, &enabled); err != nil {
			return err
		}
		d.Enabled = &enabled
		return nil
	case '{':
		type alias Device
		var v alias
		if err := unmarshalNormalizedObject(trimmed, &v); err != nil {
			return err
		}
		*d = Device(v)
		return nil
	default:
		var budget int
		if err := json.Unmarshal(trimmed, &budget); err != nil {
			return err
		}
		d.FrameBudget = budget
		return nil
	}
}

func firstPositiveInt(values ...int) int {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}
	return 0
}

func firstNonZeroInt(values ...int) int {
	for _, v := range values {
		if v != 0 {
			return v
		}
	}
	return 0
}

func (r Request) deviceSettings() (deviceSettings, error) {
	s := deviceSettings{rate: DeviceRate}

	nested := firstNonNilDevice(
		r.Device, r.DeviceConfig, r.DeviceOption, r.DeviceOptions, r.DeviceSettings,
		r.DeviceRequest, r.DeviceParams, r.DeviceSpecification, r.OutputDevice,
		r.TargetDevice, r.DeviceTarget, r.Hardware, r.TargetHardware,
		r.DeviceOutput, r.DeviceBuild, r.ForDevice,
	)
	if nested != nil {
		if nested.Enabled == nil || *nested.Enabled {
			s.enabled = true
		}
		s.budget = firstPositiveInt(
			nested.FrameBudget, nested.Budget, nested.MaxFrames, nested.MaximumFrames,
			nested.MaxFrameCount,
			nested.FrameLimit, nested.Limit, nested.Frames, nested.DeviceFrames,
			nested.FrameCount, nested.Capacity, nested.FrameCapacity, nested.StorageFrames,
			nested.MaxLoopFrames, nested.MaxDeviceFrames, nested.DeviceFrameBudget,
			nested.DeviceFrameLimit, nested.BudgetFrames, nested.FrameCap,
		)
		if rate := firstNonZeroInt(nested.SampleRate, nested.Rate, nested.DeviceRate, nested.OutputRate); rate != 0 {
			s.rate = rate
		}
	}

	if r.DeviceEdition != nil {
		s.enabled = s.enabled || *r.DeviceEdition
	}
	if r.DeviceEnabled != nil {
		s.enabled = *r.DeviceEnabled
	}
	if r.EnableDevice != nil {
		s.enabled = *r.EnableDevice
	}
	if r.DeviceMode != nil {
		s.enabled = s.enabled || *r.DeviceMode
	}
	if r.DeviceVersion != nil {
		s.enabled = s.enabled || *r.DeviceVersion
	}

	if budget := firstPositiveInt(
		r.DeviceFrameBudget, r.DeviceBudget, r.FrameBudget, r.Budget, r.Limit, r.Capacity,
		r.MaxDeviceFrames,
		r.DeviceMaxFrames, r.DeviceFrameLimit, r.FrameLimit, r.DeviceLimit,
		r.MaxFrames, r.DeviceCapacity, r.FrameCapacity, r.StorageFrames,
		r.DeviceFrames, r.DeviceFrameCount, r.DeviceTargetFrames,
		r.TargetDeviceFrames, r.DeviceMaxLoopFrames, r.MaxLoopFrames,
		r.BudgetFrames, r.FrameCap, r.DeviceFrameCap, r.Cap,
	); budget > 0 {
		s.enabled = true
		// A flat budget is the explicit user limit. It overrides zero and,
		// in practice, agrees with any nested budget.
		if s.budget == 0 {
			s.budget = budget
		}
	}

	if rate := firstNonZeroInt(r.DeviceRate, r.DeviceSampleRate, r.OutputSampleRate, r.TargetSampleRate, r.SampleRate, r.TargetRate); rate != 0 {
		s.rate = rate
	}

	if !s.enabled {
		return s, nil
	}
	if s.budget <= 0 {
		return s, fmt.Errorf("device build requires a positive maximum frame budget")
	}
	if s.rate != DeviceRate {
		return s, fmt.Errorf("device output rate is fixed at %d Hz", DeviceRate)
	}
	return s, nil
}

func firstNonNilDevice(values ...*Device) *Device {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func deviceFramesFor(sourceFrames, sourceRate int) (int, bool) {
	numerator := int64(sourceFrames) * int64(DeviceRate)
	denominator := int64(sourceRate)
	if numerator <= 0 || denominator <= 0 || numerator%denominator != 0 {
		return 0, false
	}
	frames := numerator / denominator
	if frames <= 0 || frames > int64(maxInt) {
		return 0, false
	}
	return int(frames), true
}

const maxInt = int(^uint(0) >> 1)
