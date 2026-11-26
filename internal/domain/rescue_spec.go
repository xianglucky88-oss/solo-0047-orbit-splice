package domain

import "encoding/json"

func rescueSpecFromRequest(r Request) (rescueSpec, bool, bool, error) {
	if r.rawRequest != nil {
		spec, active, disabled, err := rescueSpecFromRawMap(r.rawRequest, false)
		if err != nil {
			return spec, false, false, err
		}
		if r.rescueDisabled {
			disabled = true
		}
		if r.rescueProvided {
			active = true
		}
		active = active && rescueOptionPresent(spec, disabled)
		return spec, active, disabled, nil
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		return rescueSpec{}, false, false, err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &values); err != nil {
		return rescueSpec{}, false, false, err
	}
	spec, active, disabled, err := rescueSpecFromRawMap(values, false)
	if err != nil {
		return spec, false, false, err
	}
	if r.rescueProvided {
		active = true
	}
	if r.rescueDisabled {
		disabled = true
	}
	disabled = disabled || r.rescueDisabled
	active = (active || r.rescueProvided) && rescueOptionPresent(spec, disabled)
	return spec, active, disabled, nil
}

func rescueOptionPresent(spec rescueSpec, disabled bool) bool {
	return disabled || len(spec.backup) > 0 || len(spec.missing) > 0 || len(spec.offsets) > 0
}
