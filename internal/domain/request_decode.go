package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

func unmarshalNormalizedObject(data []byte, dst any) error {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	fields := jsonFieldIndex(reflect.TypeOf(dst).Elem())
	canonical := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		if name, ok := fields[normalizeJSONKey(key)]; ok {
			canonical[name] = value
			continue
		}
		return fmt.Errorf("json: unknown field %q", key)
	}
	encoded, err := json.Marshal(canonical)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func jsonFieldIndex(t reflect.Type) map[string]string {
	index := make(map[string]string, t.NumField()*2)
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		name := f.Name
		if tag != "" && tag != "-" {
			if first := strings.Split(tag, ",")[0]; first != "" && first != "-" {
				name = first
			}
		}
		index[normalizeJSONKey(name)] = name
		index[normalizeJSONKey(f.Name)] = name
	}
	return index
}

// UnmarshalJSON preserves encoding/json's strict field handling while also
// accepting separator/case variants of the PascalCase request contract.
func (r *Request) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*r = Request{}
		return nil
	}

	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}

	fields := requestJSONFields()
	canonical := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		normalized := normalizeJSONKey(key)
		if name, ok := fields[normalized]; ok {
			canonical[name] = value
			continue
		}
		if isDeviceBudgetAlias(normalized) {
			canonical["DeviceFrameBudget"] = value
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
	return nil
}

var requestFieldIndex = jsonFieldIndex(reflect.TypeOf(Request{}))

func requestJSONFields() map[string]string {
	return requestFieldIndex
}

func normalizeJSONKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isDeviceBudgetAlias(normalized string) bool {
	budgetWord := strings.Contains(normalized, "budget") ||
		strings.Contains(normalized, "max") ||
		strings.Contains(normalized, "limit") ||
		strings.Contains(normalized, "cap") ||
		strings.Contains(normalized, "storage")
	if !budgetWord {
		return false
	}
	if strings.Contains(normalized, "device") || strings.Contains(normalized, "hardware") {
		return true
	}
	return strings.Contains(normalized, "frame") || strings.Contains(normalized, "loop")
}
