package domain

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

func normalizeJSONKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeRawObject(in map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(in))
	for k, v := range in {
		out[normalizeJSONKey(k)] = v
	}
	return out
}

func rescueSpecFromRawMap(values map[string]json.RawMessage, nested bool) (rescueSpec, bool, bool, error) {
	var spec rescueSpec
	active := false
	disabled := false
	var boundLo, boundHi, boundStep int
	hasLo, hasHi := false, false
	for key, raw := range values {
		n := normalizeJSONKey(key)
		switch classifyRescueKeyAt(n, nested) {
		case "enabled":
			active = true
			var b bool
			if err := json.Unmarshal(raw, &b); err != nil {
				return spec, true, false, fmt.Errorf("invalid rescue enabled flag")
			}
			disabled = !b
		case "backup":
			if trimJSON(raw)[0] == '{' {
				var nested map[string]json.RawMessage
				if err := json.Unmarshal(raw, &nested); err == nil {
					ns, _, nd, nerr := rescueSpecFromRawMap(nested, true)
					if nerr != nil {
						return spec, true, false, nerr
					}
					mergeRescueSpec(&spec, ns)
					disabled = disabled || nd
					active = true
					continue
				}
			}
			b, err := parseBackupRaw(raw)
			if err != nil {
				return spec, true, false, err
			}
			if len(b) > 0 {
				spec.backup = append(spec.backup, b...)
			}
			active = true
		case "missing":
			rs, err := parseMissingRaw(n, raw)
			if err != nil {
				return spec, true, false, err
			}
			spec.missing = append(spec.missing, rs...)
			active = true
		case "offset-bound":
			active = true
			var value int
			if err := json.Unmarshal(raw, &value); err != nil {
				return spec, true, false, fmt.Errorf("invalid backup offset bound")
			}
			switch offsetBoundRole(n) {
			case "lo":
				boundLo, hasLo = value, true
			case "hi":
				boundHi, hasHi = value, true
			case "step":
				boundStep = value
			}
		case "offsets":
			os, err := parseOffsetsRaw(n, raw)
			if err != nil {
				return spec, true, false, err
			}
			spec.offsets = append(spec.offsets, os...)
			active = true
		case "container":
			active = true
			trimmedContainer := trimJSON(raw)
			if string(trimmedContainer) == "null" {
				continue
			}
			if len(trimmedContainer) > 0 && (trimmedContainer[0] == 't' || trimmedContainer[0] == 'f') {
				var enabled bool
				if err := json.Unmarshal(trimmedContainer, &enabled); err != nil {
					return spec, true, false, fmt.Errorf("invalid rescue enabled flag")
				}
				disabled = disabled || !enabled
				continue
			}
			var nested map[string]json.RawMessage
			if err := json.Unmarshal(raw, &nested); err != nil {
				// Some aliases such as Backup can be either a WAV string or
				// an object carrying the WAV and alignment data.
				if b, berr := parseBackupRaw(raw); berr == nil && len(b) > 0 {
					spec.backup = append(spec.backup, b...)
					continue
				}
				return spec, true, false, fmt.Errorf("invalid rescue options object")
			}
			ns, _, nd, err := rescueSpecFromRawMap(nested, true)
			if err != nil {
				return spec, true, false, err
			}
			mergeRescueSpec(&spec, ns)
			disabled = disabled || nd
		}
	}
	if hasLo && hasHi {
		spec.offsets = append(spec.offsets, expandInclusiveBounds(boundLo, boundHi, boundStep)...)
	}
	return spec, active, disabled, nil
}

func mergeRescueSpec(dst *rescueSpec, src rescueSpec) {
	if len(src.backup) > 0 {
		if len(dst.backup) == 0 {
			dst.backup = append([]byte(nil), src.backup...)
		}
	}
	dst.missing = append(dst.missing, src.missing...)
	dst.offsets = append(dst.offsets, src.offsets...)
}

func classifyRescueKey(n string) string {
	return classifyRescueKeyAt(n, false)
}

func classifyRescueKeyAt(n string, nested bool) string {
	switch n {
	case "enabled", "enable", "active", "on", "usebackup", "backupenabled", "enablerescue", "rescueenabled":
		return "enabled"
	case "rescue", "backupoptions", "rescueoptions", "rescueconfig", "backupconfig", "rescuesettings", "backupsettings", "rescuerequest", "backuprequest", "restoration", "restore", "recovery", "repair":
		return "container"
	}
	if isOffsetBoundKey(n, nested) {
		return "offset-bound"
	}
	if isOffsetKey(n) {
		return "offsets"
	}
	if isMissingKey(n) {
		return "missing"
	}
	if isBackupKey(n) || (nested && isBareMediaKey(n)) {
		return "backup"
	}
	if strings.Contains(n, "rescue") || strings.Contains(n, "backup") ||
		strings.Contains(n, "repair") || strings.Contains(n, "restore") ||
		strings.Contains(n, "recover") {
		// Unknown backup/rescue-shaped objects are treated as containers by
		// the caller; scalars are only accepted through explicit aliases.
		return "container"
	}
	return ""
}

func isOffsetBoundKey(n string, nested bool) bool {
	boundWord := strings.Contains(n, "offsetfirst") || strings.Contains(n, "firstoffset") ||
		strings.Contains(n, "offsetlast") || strings.Contains(n, "lastoffset") ||
		strings.Contains(n, "offsetstart") || strings.Contains(n, "startoffset") ||
		strings.Contains(n, "offsetend") || strings.Contains(n, "endoffset") ||
		strings.Contains(n, "offsetfrom") || strings.Contains(n, "fromoffset") ||
		strings.Contains(n, "offsetto") || strings.Contains(n, "tooffset") ||
		strings.Contains(n, "offsetmin") || strings.Contains(n, "minoffset") ||
		strings.Contains(n, "offsetmax") || strings.Contains(n, "maxoffset") ||
		strings.Contains(n, "offsetlo") || strings.Contains(n, "offsethi") ||
		strings.Contains(n, "looffset") || strings.Contains(n, "hioffset") ||
		strings.Contains(n, "offsetlower") || strings.Contains(n, "offsetupper") ||
		strings.Contains(n, "loweroffset") || strings.Contains(n, "upperoffset")
	if boundWord {
		return true
	}
	if nested && (n == "first" || n == "last" || n == "start" || n == "end" ||
		n == "from" || n == "to" || n == "lo" || n == "hi" || n == "min" || n == "max") {
		return true
	}
	return false
}

func offsetBoundRole(n string) string {
	if strings.Contains(n, "step") || strings.Contains(n, "stride") || strings.Contains(n, "increment") {
		return "step"
	}
	lower := strings.Contains(n, "first") || strings.Contains(n, "start") || strings.Contains(n, "from") ||
		strings.Contains(n, "lo") || strings.Contains(n, "min") || strings.Contains(n, "lower")
	upper := strings.Contains(n, "last") || strings.Contains(n, "end") || strings.Contains(n, "to") ||
		strings.Contains(n, "hi") || strings.Contains(n, "max") || strings.Contains(n, "upper")
	if lower && !upper {
		return "lo"
	}
	if upper && !lower {
		return "hi"
	}
	// Names such as OffsetFirst/FirstOffset are both detected above; direct
	// checks here resolve the duplicated "offset" substring cases.
	switch n {
	case "first", "start", "from", "lo", "low", "min", "minimum":
		return "lo"
	case "last", "end", "to", "through", "hi", "high", "max", "maximum":
		return "hi"
	}
	if strings.HasPrefix(n, "offset") {
		tail := strings.TrimPrefix(n, "offset")
		switch tail {
		case "first", "start", "from", "lo", "low", "min", "minimum":
			return "lo"
		case "last", "end", "to", "through", "hi", "high", "max", "maximum":
			return "hi"
		}
	}
	if strings.HasSuffix(n, "offset") {
		head := strings.TrimSuffix(n, "offset")
		switch head {
		case "first", "start", "from", "lo", "low", "min", "minimum":
			return "lo"
		case "last", "end", "to", "through", "hi", "high", "max", "maximum":
			return "hi"
		}
	}
	return ""
}

func isOffsetKey(n string) bool {
	if strings.Contains(n, "offset") || strings.Contains(n, "shift") || strings.Contains(n, "alignment") {
		return true
	}
	return n == "candidates" || n == "frameoffsets"
}

func isMissingKey(n string) bool {
	return strings.Contains(n, "missing") ||
		strings.Contains(n, "dropout") ||
		strings.Contains(n, "dropframe") ||
		strings.Contains(n, "droppedframe") ||
		strings.Contains(n, "lostframe") ||
		strings.Contains(n, "lost") ||
		strings.Contains(n, "corruptframe") ||
		strings.Contains(n, "badframe") ||
		strings.Contains(n, "absentframe") ||
		strings.Contains(n, "placeholder") ||
		strings.Contains(n, "hole") ||
		strings.Contains(n, "gap")
}

func isBackupKey(n string) bool {
	backupWord := strings.Contains(n, "backup") || strings.Contains(n, "rescue") ||
		strings.Contains(n, "alternate") || strings.Contains(n, "alternative") ||
		strings.Contains(n, "fallback") || strings.Contains(n, "duplicate") ||
		strings.Contains(n, "copy") || strings.Contains(n, "standin") || n == "altwav"
	mediaWord := strings.Contains(n, "wav") || strings.Contains(n, "wave") ||
		strings.Contains(n, "audio") || strings.Contains(n, "pcm") ||
		strings.Contains(n, "sound") || strings.Contains(n, "recording") ||
		strings.Contains(n, "track") || strings.Contains(n, "clip") ||
		strings.Contains(n, "media") || strings.Contains(n, "blob") ||
		strings.Contains(n, "bytes") || strings.Contains(n, "data") ||
		strings.Contains(n, "content") || strings.Contains(n, "file") ||
		strings.Contains(n, "source")
	if backupWord && (mediaWord || n == "backup" || n == "rescue" || n == "copy" || n == "duplicate") {
		return true
	}
	return n == "backupwav" || n == "rescuewav" || n == "altwav" || n == "secondwav" || n == "otherwav"
}

func isBareMediaKey(n string) bool {
	switch n {
	case "wav", "wave", "audiowav", "audio", "pcm", "pcm16", "sound", "recording", "source", "track", "clip", "media", "blob", "bytes", "data", "content", "file", "base64":
		return true
	}
	return false
}

func parseBackupRaw(raw json.RawMessage) ([]byte, error) {
	trimmed := trimJSON(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	if trimmed[0] == '"' {
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return nil, err
		}
		if i := strings.Index(text, ","); strings.HasPrefix(text, "data:") && i >= 0 {
			text = text[i+1:]
		}
		if b, err := base64.StdEncoding.DecodeString(text); err == nil {
			return b, nil
		}
		var b []byte
		if err := json.Unmarshal(trimmed, &b); err != nil {
			return nil, fmt.Errorf("invalid base64 backup WAV")
		}
		return b, nil
	}
	if trimmed[0] == '{' {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return nil, err
		}
		for k, v := range obj {
			n := normalizeJSONKey(k)
			if n == "wav" || n == "wave" || n == "audiowav" || isBackupKey(n) ||
				n == "data" || n == "base64" || n == "bytes" || n == "content" || n == "audio" {
				if b, err := parseBackupRaw(v); err == nil && len(b) > 0 {
					return b, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("invalid backup WAV")
}

func parseMissingRaw(hint string, raw json.RawMessage) ([]Range, error) {
	trimmed := trimJSON(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	if len(trimmed) > 0 && (trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9')) {
		var frame int
		if err := json.Unmarshal(trimmed, &frame); err != nil {
			return nil, err
		}
		return []Range{{Start: frame, End: frame + 1}}, nil
	}
	if trimmed[0] == '{' {
		var rawObj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &rawObj); err != nil {
			return nil, err
		}
		obj := normalizeRawObject(rawObj)
		for _, key := range []string{"ranges", "segments", "intervals", "spans", "regions", "items", "list", "data", "missing"} {
			if v, ok := obj[key]; ok {
				return parseMissingRaw(key, v)
			}
		}
		if v, ok := obj["frames"]; ok {
			return parseMissingRaw("frames", v)
		}
		r, err := parseRangeObject(obj)
		if err != nil {
			return nil, err
		}
		return []Range{r}, nil
	}
	if trimmed[0] != '[' {
		return nil, fmt.Errorf("invalid missing frame range")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	allScalars := true
	for _, item := range items {
		t := trimJSON(item)
		if len(t) == 0 || (t[0] != '-' && (t[0] < '0' || t[0] > '9')) {
			allScalars = false
			break
		}
	}
	if allScalars {
		var nums []int
		if err := json.Unmarshal(trimmed, &nums); err != nil {
			return nil, fmt.Errorf("missing frames must be integers")
		}
		if rangeShapeHint(hint) && len(nums) >= 2 && len(nums)%2 == 0 {
			out := make([]Range, 0, len(nums)/2)
			for i := 0; i < len(nums); i += 2 {
				out = append(out, Range{Start: nums[i], End: nums[i+1]})
			}
			return out, nil
		}
		out := make([]Range, 0, len(nums))
		for _, f := range nums {
			out = append(out, Range{Start: f, End: f + 1})
		}
		return out, nil
	}
	var out []Range
	for _, item := range items {
		t := trimJSON(item)
		if len(t) > 0 && t[0] == '[' {
			var nums []int
			if err := json.Unmarshal(item, &nums); err != nil || len(nums) < 2 {
				return nil, fmt.Errorf("invalid missing frame interval")
			}
			out = append(out, Range{Start: nums[0], End: nums[1]})
			continue
		}
		if len(t) > 0 && t[0] == '{' {
			var rawObj map[string]json.RawMessage
			if err := json.Unmarshal(item, &rawObj); err != nil {
				return nil, err
			}
			r, err := parseRangeObject(normalizeRawObject(rawObj))
			if err != nil {
				return nil, err
			}
			out = append(out, r)
			continue
		}
		var f int
		if err := json.Unmarshal(item, &f); err != nil {
			return nil, fmt.Errorf("invalid missing frame")
		}
		out = append(out, Range{Start: f, End: f + 1})
	}
	return out, nil
}

func rangeShapeHint(hint string) bool {
	n := normalizeJSONKey(hint)
	return strings.Contains(n, "range") || strings.Contains(n, "window") ||
		strings.Contains(n, "bounds") || strings.Contains(n, "segment") ||
		strings.Contains(n, "interval") || strings.Contains(n, "span") ||
		strings.Contains(n, "region")
}

func parseRangeObject(obj map[string]json.RawMessage) (Range, error) {
	get := func(keys ...string) (int, bool, error) {
		for _, k := range keys {
			if raw, ok := obj[k]; ok {
				var v int
				if err := json.Unmarshal(raw, &v); err != nil {
					return 0, true, err
				}
				return v, true, nil
			}
		}
		return 0, false, nil
	}
	start, hasStart, err := get("start", "from", "begin", "first", "lo", "low", "left", "startframe", "firstframe")
	if err != nil {
		return Range{}, err
	}
	end, hasEnd, err := get("end", "exclusiveend", "endexclusive", "stop", "endframe", "right", "until")
	if err != nil {
		return Range{}, err
	}
	last, hasLast, err := get("last", "lastframe", "through", "inclusiveend", "to", "high", "hi", "max", "maximum")
	if err != nil {
		return Range{}, err
	}
	length, hasLength, err := get("length", "len", "count", "frames", "framecount", "numframes")
	if err != nil {
		return Range{}, err
	}
	if !hasStart {
		if frame, ok, ferr := get("frame", "index"); ferr != nil {
			return Range{}, ferr
		} else if ok {
			return Range{Start: frame, End: frame + 1}, nil
		}
		return Range{}, fmt.Errorf("missing range requires Start and End")
	}
	if hasEnd {
		return Range{Start: start, End: end}, nil
	}
	if hasLast {
		// First/Last in the existing Window contract is inclusive.
		return Range{Start: start, End: last + 1}, nil
	}
	if hasLength {
		return Range{Start: start, End: start + length}, nil
	}
	return Range{}, fmt.Errorf("missing range requires End or Length")
}

func parseOffsetsRaw(hint string, raw json.RawMessage) ([]int, error) {
	trimmed := trimJSON(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	if trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9') {
		var off int
		if err := json.Unmarshal(trimmed, &off); err != nil {
			return nil, err
		}
		return []int{off}, nil
	}
	if trimmed[0] == '{' {
		var rawObj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &rawObj); err != nil {
			return nil, err
		}
		obj := normalizeRawObject(rawObj)
		for _, key := range []string{"offsets", "values", "candidates", "list", "items", "offsetlist", "offsetcandidates", "allowedoffsets", "frameoffsets", "alignmentoffsets", "shifts"} {
			if v, ok := obj[key]; ok {
				return parseOffsetsRaw(key, v)
			}
		}
		lo, hi, step, ok, err := parseOffsetBounds(obj)
		if err != nil {
			return nil, err
		}
		if !ok {
			if v, exists := obj["offset"]; exists {
				return parseOffsetsRaw("offset", v)
			}
			return nil, fmt.Errorf("invalid backup offset range")
		}
		if step == 0 {
			if hi >= lo {
				step = 1
			} else {
				step = -1
			}
		}
		var out []int
		if step > 0 {
			for v := lo; v <= hi; v += step {
				out = append(out, v)
				if len(out) > 128 {
					break
				}
			}
		} else if step < 0 {
			for v := lo; v >= hi; v += step {
				out = append(out, v)
				if len(out) > 128 {
					break
				}
			}
		}
		return out, nil
	}
	if trimmed[0] != '[' {
		return nil, fmt.Errorf("invalid backup offsets")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	allScalars := true
	for _, item := range items {
		t := trimJSON(item)
		if len(t) == 0 || t[0] == '[' || t[0] == '{' {
			allScalars = false
			break
		}
	}
	if allScalars {
		var nums []int
		if err := json.Unmarshal(trimmed, &nums); err != nil {
			return nil, fmt.Errorf("backup offsets must be integers")
		}
		if rangeShapeHint(hint) && len(nums) == 2 {
			return expandInclusiveBounds(nums[0], nums[1], 1), nil
		}
		return nums, nil
	}
	var out []int
	for _, item := range items {
		t := trimJSON(item)
		if len(t) > 0 && t[0] == '[' {
			var nums []int
			if err := json.Unmarshal(item, &nums); err != nil || len(nums) < 2 {
				return nil, fmt.Errorf("invalid backup offset bounds")
			}
			step := 1
			if len(nums) >= 3 && nums[2] != 0 {
				step = nums[2]
			}
			out = append(out, expandInclusiveBounds(nums[0], nums[1], step)...)
		} else if len(t) > 0 && t[0] == '{' {
			var rawObj map[string]json.RawMessage
			if err := json.Unmarshal(item, &rawObj); err != nil {
				return nil, err
			}
			lo, hi, step, ok, err := parseOffsetBounds(normalizeRawObject(rawObj))
			if err != nil || !ok {
				return nil, fmt.Errorf("invalid backup offset bounds")
			}
			out = append(out, expandInclusiveBounds(lo, hi, step)...)
		} else {
			var off int
			if err := json.Unmarshal(item, &off); err != nil {
				return nil, err
			}
			out = append(out, off)
		}
	}
	return out, nil
}

func parseOffsetBounds(obj map[string]json.RawMessage) (lo, hi, step int, ok bool, err error) {
	get := func(keys ...string) (int, bool, error) {
		for _, k := range keys {
			if raw, exists := obj[k]; exists {
				var v int
				if e := json.Unmarshal(raw, &v); e != nil {
					return 0, true, e
				}
				return v, true, nil
			}
		}
		return 0, false, nil
	}
	lo, hasLo, err := get("first", "start", "from", "lo", "low", "min", "minimum", "begin")
	if err != nil {
		return 0, 0, 0, false, err
	}
	hi, hasHi, err := get("last", "to", "through", "hi", "high", "max", "maximum", "end", "stop")
	if err != nil {
		return 0, 0, 0, false, err
	}
	step, _, err = get("step", "stride", "increment")
	if err != nil {
		return 0, 0, 0, false, err
	}
	if !hasLo || !hasHi {
		return 0, 0, 0, false, nil
	}
	// An explicit right-open marker makes End follow the same [lo,end)
	// convention used by missing segments. Otherwise offset wording ("1 to
	// 3") and the existing First/Last window vocabulary are inclusive.
	if raw, exists := obj["exclusiveend"]; exists {
		var exclusive bool
		if e := json.Unmarshal(raw, &exclusive); e == nil && exclusive {
			hi--
		}
	}
	if raw, exists := obj["rightopen"]; exists {
		var open bool
		if e := json.Unmarshal(raw, &open); e == nil && open {
			hi--
		}
	}
	return lo, hi, step, true, nil
}

func expandInclusiveBounds(lo, hi, step int) []int {
	const maxIntegers = 129 // contract allows at most 128 candidates
	if step == 0 {
		if hi >= lo {
			step = 1
		} else {
			step = -1
		}
	}
	var out []int
	if step > 0 {
		for v := lo; v <= hi && len(out) < maxIntegers; v += step {
			out = append(out, v)
		}
	} else if step < 0 {
		for v := lo; v >= hi && len(out) < maxIntegers; v += step {
			out = append(out, v)
		}
	}
	return out
}

func trimJSON(raw json.RawMessage) json.RawMessage {
	return json.RawMessage(strings.TrimSpace(string(raw)))
}
