package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// UnmarshalJSON accepts the original PascalCase contract together with the
// small set of natural aliases for the ring controls.  Unknown fields remain
// errors so the HTTP 400 contract is preserved.
func (r *Request) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	ringValues := make(map[string]json.RawMessage)
	ringRequested := false

	for key, value := range raw {
		name := normalizeJSONKey(key)
		switch name {
		case "wav":
			if err := json.Unmarshal(value, &r.WAV); err != nil {
				return err
			}
		case "start", "startwindow", "startrange":
			window, err := decodeWindow(value)
			if err != nil {
				return err
			}
			r.Start = window
		case "end", "endwindow", "endrange":
			window, err := decodeWindow(value)
			if err != nil {
				return err
			}
			r.End = window
		case "startfirst":
			if err := json.Unmarshal(value, &r.Start.First); err != nil {
				return err
			}
		case "startlast":
			if err := json.Unmarshal(value, &r.Start.Last); err != nil {
				return err
			}
		case "endfirst":
			if err := json.Unmarshal(value, &r.End.First); err != nil {
				return err
			}
		case "endlast":
			if err := json.Unmarshal(value, &r.End.Last); err != nil {
				return err
			}
		case "startframe", "startpoint", "startindex":
			var frame int
			if err := json.Unmarshal(value, &frame); err != nil {
				return err
			}
			r.Start = Window{First: frame, Last: frame}
		case "minperiod":
			if err := json.Unmarshal(value, &r.MinPeriod); err != nil {
				return err
			}
		case "maxperiod":
			if err := json.Unmarshal(value, &r.MaxPeriod); err != nil {
				return err
			}
		case "fade":
			if err := json.Unmarshal(value, &r.Fade); err != nil {
				return err
			}
		case "context":
			if err := json.Unmarshal(value, &r.Context); err != nil {
				return err
			}
		case "targetpeak":
			if err := json.Unmarshal(value, &r.TargetPeak); err != nil {
				return err
			}
		default:
			kind := ringKeyKind(name)
			if kind == "" {
				// Accept an arbitrarily named nested object if it clearly is
				// the ring parameter object.  Objects without ring fields
				// remain unknown-field errors.
				var probe map[string]json.RawMessage
				if json.Unmarshal(value, &probe) == nil && ringObjectHasScalar(probe) {
					requested, err := r.mergeRingObjectLenient(value, ringValues)
					if err != nil {
						return err
					}
					ringRequested = ringRequested || requested
					continue
				}
				return fmt.Errorf("json: unknown field %q", key)
			}
			switch kind {
			case "initial", "step", "error":
				ringValues[kind] = value
				ringRequested = true
			case "container":
				requested, err := r.mergeRingObject(value, ringValues)
				if err != nil {
					return err
				}
				if !requested && name == "delta" {
					if _, numberErr := rawInt(value); numberErr == nil {
						ringValues["step"] = value
						requested = true
					}
				}
				ringRequested = ringRequested || requested
			case "mode":
				if jsonValueIndicatesRing(value) {
					ringRequested = true
				}
			default:
				return fmt.Errorf("json: unknown field %q", key)
			}
		}
	}

	if ringRequested || len(ringValues) != 0 {
		cfg, err := ringConfigFromRaw(ringValues)
		if err != nil {
			return err
		}
		r.Ring = &cfg
		r.InitialValue = cfg.Initial
		r.Initial = cfg.Initial
		r.InitialPCM = cfg.Initial
		r.Step = cfg.Step
		r.StepSize = cfg.Step
		r.MaxError = cfg.MaxError
		r.ErrorLimit = cfg.MaxError
		r.ErrorTolerance = cfg.MaxError
	}
	return nil
}

func (r *Request) mergeRingObject(value json.RawMessage, values map[string]json.RawMessage) (bool, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(value, &object); err != nil {
		// It may be a string discriminator such as "nibble".
		return jsonValueIndicatesRing(value), nil
	}
	requested := false
	for key, raw := range object {
		name := normalizeJSONKey(key)
		kind := ringScalarKind(name)
		if kind == "" {
			if ringModeName(name) {
				continue
			}
			return false, fmt.Errorf("json: unknown ring field %q", key)
		}
		values[kind] = raw
		requested = true
	}
	return requested, nil
}

func (r *Request) mergeRingObjectLenient(value json.RawMessage, values map[string]json.RawMessage) (bool, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(value, &object); err != nil {
		return false, err
	}
	requested := false
	for key, raw := range object {
		if kind := ringScalarKind(normalizeJSONKey(key)); kind != "" {
			values[kind] = raw
			requested = true
		}
	}
	return requested, nil
}

func ringObjectHasScalar(object map[string]json.RawMessage) bool {
	for key := range object {
		if ringScalarKind(normalizeJSONKey(key)) != "" {
			return true
		}
	}
	return false
}

func normalizeJSONKey(key string) string {
	var b strings.Builder
	for _, ch := range strings.ToLower(key) {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func ringKeyKind(name string) string {
	if kind := ringScalarKind(name); kind != "" {
		return kind
	}
	if ringContainerName(name) {
		return "container"
	}
	if ringModeName(name) {
		return "mode"
	}
	return ""
}

func ringScalarKind(name string) string {
	switch {
	case name == "initial", name == "init", name == "seed", name == "seedvalue",
		name == "startvalue", name == "firstvalue", name == "basevalue", name == "previousvalue",
		name == "prevvalue", strings.Contains(name, "initial"), strings.HasPrefix(name, "init"),
		strings.Contains(name, "seed"):
		return "initial"
	case strings.Contains(name, "step"), strings.Contains(name, "percode"),
		name == "increment", name == "stride",
		name == "quantum", name == "scale":
		return "step"
	case strings.Contains(name, "error"), strings.Contains(name, "tolerance"),
		strings.Contains(name, "deviation"), name == "epsilon":
		return "error"
	default:
		return ""
	}
}

func ringContainerName(name string) bool {
	names := []string{
		"ring", "ringrequest", "ringconfig", "ringoptions", "ringparams",
		"ringparameters", "ringsettings", "ringencoding", "ringcodec",
		"delta", "deltarequest", "deltaconfig", "deltaoptions", "deltastream",
		"nibble", "nibblerequest", "nibbleconfig", "nibbleoptions", "nibblestream",
		"codec", "coding", "encoder", "encoding", "compression", "compressed",
		"stream", "codestream", "loop", "loopstream", "fan", "fanloop",
		"olddevice", "device", "params",
		"parameters", "options",
	}
	for _, candidate := range names {
		if name == candidate {
			return true
		}
	}
	for _, fragment := range []string{"ring", "nibble", "delta", "codec"} {
		if strings.Contains(name, fragment) {
			return true
		}
	}
	return false
}

func ringModeName(name string) bool {
	switch name {
	case "name", "codename", "codecname", "mode", "format", "output", "delivery", "type", "kind", "algorithm",
		"codectype", "encodingtype", "artifact", "artifacttype", "streamtype":
		return true
	default:
		return false
	}
}

func jsonValueIndicatesRing(value json.RawMessage) bool {
	trimmed := bytes.TrimSpace(value)
	if bytes.Equal(trimmed, []byte("true")) {
		return true
	}
	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return false
	}
	name := normalizeJSONKey(text)
	for _, marker := range []string{"ring", "nibble", "delta", "fan", "signed4bit", "4bit", "pcmdelta", "stream"} {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}

func unmarshalStrict(data json.RawMessage, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func decodeWindow(data json.RawMessage) (Window, error) {
	var object Window
	if err := unmarshalStrict(data, &object); err == nil {
		return object, nil
	}

	var frame int
	if err := json.Unmarshal(data, &frame); err == nil {
		return Window{First: frame, Last: frame}, nil
	}

	var pair [2]int
	if err := json.Unmarshal(data, &pair); err != nil {
		return Window{}, err
	}
	return Window{First: pair[0], Last: pair[1]}, nil
}

func ringConfigFromRaw(values map[string]json.RawMessage) (RingConfig, error) {
	cfg := RingConfig{}
	if raw, ok := values["initial"]; ok {
		v, err := rawInt(raw)
		if err != nil {
			return cfg, fmt.Errorf("InitialValue must be an integer: %w", err)
		}
		cfg.Initial = v
	}
	if raw, ok := values["step"]; ok {
		v, err := rawInt(raw)
		if err != nil {
			return cfg, fmt.Errorf("Step must be a positive integer: %w", err)
		}
		cfg.Step = v
	}
	if raw, ok := values["error"]; ok {
		v, err := rawInt(raw)
		if err != nil {
			return cfg, fmt.Errorf("MaxError must be a non-negative integer: %w", err)
		}
		cfg.MaxError = v
	}
	return cfg, nil
}

func rawInt(raw json.RawMessage) (int, error) {
	number, err := rawNumber(raw)
	if err != nil {
		return 0, err
	}
	if number != float64(int64(number)) {
		return 0, strconv.ErrSyntax
	}
	return int(number), nil
}

func rawNumber(raw json.RawMessage) (float64, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return 0, err
	}
	switch v := value.(type) {
	case json.Number:
		return v.Float64()
	case float64:
		return v, nil
	default:
		return 0, fmt.Errorf("expected number")
	}
}
