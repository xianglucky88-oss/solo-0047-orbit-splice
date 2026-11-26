package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// UnmarshalJSON accepts the existing {"First":n,"Last":m} window and compact
// scalar/array/object aliases used by callers describing the same search range.
func (w *Window) UnmarshalJSON(data []byte) error {
	t := trimJSON(data)
	if bytes.Equal(t, []byte("null")) {
		*w = Window{}
		return nil
	}
	if len(t) > 0 && (t[0] == '-' || (t[0] >= '0' && t[0] <= '9')) {
		var v int
		if err := json.Unmarshal(t, &v); err != nil {
			return err
		}
		*w = Window{First: v, Last: v}
		return nil
	}
	if len(t) > 0 && t[0] == '[' {
		var values []int
		if err := json.Unmarshal(t, &values); err != nil {
			return err
		}
		switch len(values) {
		case 1:
			*w = Window{First: values[0], Last: values[0]}
		case 2:
			*w = Window{First: values[0], Last: values[1]}
		default:
			return fmt.Errorf("window requires one or two integers")
		}
		return nil
	}
	if len(t) == 0 || t[0] != '{' {
		return fmt.Errorf("invalid window")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(t, &raw); err != nil {
		return err
	}
	obj := normalizeRawObject(raw)
	allowed := map[string]bool{
		"first": true, "start": true, "from": true, "lo": true, "low": true,
		"min": true, "minimum": true, "begin": true, "left": true,
		"last": true, "end": true, "to": true, "through": true, "hi": true,
		"high": true, "max": true, "maximum": true, "stop": true, "finish": true,
	}
	for key := range obj {
		if !allowed[key] {
			return fmt.Errorf("json: unknown window field %q", key)
		}
	}
	get := func(keys ...string) (int, bool, error) {
		for _, key := range keys {
			if raw, ok := obj[key]; ok {
				var v int
				if err := json.Unmarshal(raw, &v); err != nil {
					return 0, true, err
				}
				return v, true, nil
			}
		}
		return 0, false, nil
	}
	first, hasFirst, err := get("first", "start", "from", "lo", "low", "min", "minimum", "begin", "left")
	if err != nil {
		return err
	}
	last, hasLast, err := get("last", "end", "to", "through", "hi", "high", "max", "maximum", "stop", "finish")
	if err != nil {
		return err
	}
	if !hasFirst || !hasLast {
		return fmt.Errorf("window requires First and Last")
	}
	*w = Window{First: first, Last: last}
	return nil
}

// UnmarshalJSON keeps the existing PascalCase contract and DisallowUnknownFields
// behaviour, while accepting case/separator variants of the rescue fields.
func (r *Request) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*r = Request{}
		return nil
	}

	var values map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &values); err != nil {
		return err
	}
	fields := requestJSONFieldIndex()
	canonical := make(map[string]json.RawMessage, len(values))
	rescueProvided := false
	for key, raw := range values {
		n := normalizeJSONKey(key)
		if isPeriodRangeKey(n) {
			minPeriod, maxPeriod, ok, err := parsePeriodBounds(raw)
			if err != nil {
				return err
			}
			if ok {
				minRaw, _ := json.Marshal(minPeriod)
				maxRaw, _ := json.Marshal(maxPeriod)
				canonical["MinPeriod"] = minRaw
				canonical["MaxPeriod"] = maxRaw
			}
			continue
		}
		if name, ok := fields[n]; ok {
			canonical[name] = raw
			if classifyRescueKeyAt(n, false) != "" {
				rescueProvided = true
			}
			continue
		}
		if name, ok := knownKeyAlias(n); ok {
			canonical[name] = raw
			if classifyRescueKeyAt(n, false) != "" {
				rescueProvided = true
			}
			continue
		}
		if kind := classifyRescueKeyAt(n, false); kind != "" {
			rescueProvided = true
			// Keep the raw key for the flexible rescue decoder. Also feed it
			// to the canonical decoder when it happens to match a field name;
			// otherwise only rawRequest sees it.
			if name, ok := fields[n]; ok {
				canonical[name] = raw
			}
			continue
		}
		return fmt.Errorf("json: unknown field %q", key)
	}

	encoded, err := json.Marshal(canonical)
	if err != nil {
		return err
	}
	type plain Request
	var decoded plain
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&decoded); err != nil {
		return err
	}
	*r = Request(decoded)
	r.rawRequest = values
	r.rescueProvided = rescueProvided
	return nil
}

func applyConveniencePeriod(r *Request) error {
	if r.MinPeriod != 0 || r.MaxPeriod != 0 {
		return nil
	}
	for _, value := range []any{r.Period, r.PeriodRange} {
		if value == nil {
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		minPeriod, maxPeriod, ok, err := parsePeriodBounds(raw)
		if err != nil {
			return err
		}
		if ok {
			r.MinPeriod, r.MaxPeriod = minPeriod, maxPeriod
			return nil
		}
	}
	return nil
}

func isPeriodRangeKey(n string) bool {
	switch n {
	case "period", "periodframes", "periodframe", "periodrange", "periodwindow", "periodbounds", "periodconstraint",
		"periodframesrange", "loopperiod", "loopperiodframes", "loopperiodrange", "periodlength":
		return true
	}
	return false
}

func parsePeriodBounds(raw json.RawMessage) (int, int, bool, error) {
	t := trimJSON(raw)
	if bytes.Equal(t, []byte("null")) {
		return 0, 0, false, nil
	}
	if len(t) > 0 && (t[0] == '-' || (t[0] >= '0' && t[0] <= '9')) {
		var v int
		if err := json.Unmarshal(t, &v); err != nil {
			return 0, 0, false, err
		}
		return v, v, true, nil
	}
	if len(t) > 0 && t[0] == '[' {
		var values []int
		if err := json.Unmarshal(t, &values); err != nil {
			return 0, 0, false, err
		}
		if len(values) == 1 {
			return values[0], values[0], true, nil
		}
		if len(values) == 2 {
			return values[0], values[1], true, nil
		}
		return 0, 0, false, fmt.Errorf("period range requires one or two integers")
	}
	if len(t) > 0 && t[0] == '{' {
		var rawObj map[string]json.RawMessage
		if err := json.Unmarshal(t, &rawObj); err != nil {
			return 0, 0, false, err
		}
		obj := normalizeRawObject(rawObj)
		get := func(keys ...string) (int, bool, error) {
			for _, key := range keys {
				if v, ok := obj[key]; ok {
					var n int
					if err := json.Unmarshal(v, &n); err != nil {
						return 0, true, err
					}
					return n, true, nil
				}
			}
			return 0, false, nil
		}
		lo, hasLo, err := get("minperiod", "min", "minimum", "from", "lo", "lower", "first")
		if err != nil {
			return 0, 0, false, err
		}
		hi, hasHi, err := get("maxperiod", "max", "maximum", "to", "hi", "upper", "last")
		if err != nil {
			return 0, 0, false, err
		}
		if hasLo && hasHi {
			return lo, hi, true, nil
		}
		if v, has, err := get("period", "frames", "value", "fixed"); err != nil {
			return 0, 0, false, err
		} else if has {
			return v, v, true, nil
		}
	}
	return 0, 0, false, fmt.Errorf("invalid period range")
}

func knownKeyAlias(n string) (string, bool) {
	switch n {
	case "main", "mainwav", "primary", "primarywav", "sourcewav", "audiowav", "wavbase64":
		return "WAV", true
	case "startframe", "startwindow", "startrange":
		return "Start", true
	case "endframe", "endwindow", "endrange":
		return "End", true
	case "minframes", "minimumperiod", "minperiodframes":
		return "MinPeriod", true
	case "maxframes", "maximumperiod", "maxperiodframes":
		return "MaxPeriod", true
	case "fadeframes", "crossfade", "crossfadeframes", "fadelength":
		return "Fade", true
	case "contextframes", "comparisonwindow", "comparewindow", "contextwindow":
		return "Context", true
	case "peak", "targetpeaklevel", "peaktarget":
		return "TargetPeak", true
	}
	return "", false
}

func requestJSONFieldIndex() map[string]string {
	t := reflect.TypeOf(Request{})
	index := make(map[string]string, t.NumField()*2)
	for i := range t.NumField() {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		name := f.Name
		tag := f.Tag.Get("json")
		if tag != "" && tag != "-" {
			if first := strings.Split(tag, ",")[0]; first != "" && first != "-" {
				name = first
			}
		}
		index[normalizeJSONKey(name)] = f.Name
		index[normalizeJSONKey(f.Name)] = f.Name
	}
	return index
}

// UnmarshalJSON accepts the canonical object form as well as compact pairs and
// flat frame-index lists.
func (rs *Ranges) UnmarshalJSON(data []byte) error {
	parsed, err := parseMissingRaw("MissingRanges", data)
	if err != nil {
		return err
	}
	*rs = Ranges(parsed)
	return nil
}
