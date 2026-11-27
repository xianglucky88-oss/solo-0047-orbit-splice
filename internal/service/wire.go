package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"example.local/orbit-splice/internal/domain"
)

// command is the decoded build request: exactly one of Single/Bundle is used.
type command struct {
	Multi  bool
	Single domain.Request
	Bundle domain.Bundle
}

// decodeBuild preserves the original JSON/media/size contract and additionally
// recognizes layered bundle documents under a variety of field spellings.
func decodeBuild(w http.ResponseWriter, r *http.Request) (command, int, error) {
	var cmd command
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return cmd, 415, errors.New("expected application/json")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 3<<20))
	if err != nil {
		return cmd, decodeStatus(err), errors.New("invalid request document")
	}
	cmd, err = parseBuild(raw, r.URL.Query())
	if err != nil {
		return cmd, 400, errors.New("invalid request document")
	}
	return cmd, 0, nil
}

func compileCommand(c command) ([]byte, error) {
	if c.Multi {
		return domain.BuildBundle(c.Bundle)
	}
	return compile(c.Single)
}

// parseBuild distinguishes old single-layer documents from layered bundles.
func parseBuild(raw []byte, query map[string][]string) (command, error) {
	trimmed := bytes.TrimLeft(raw, " \t\r\n")
	if len(trimmed) == 0 {
		return command{}, errors.New("empty document")
	}

	// Top-level array: [layer, layer, ...] with ?margin= on the query string.
	if trimmed[0] == '[' {
		parsed, err := parseLayerArray(raw)
		if err != nil {
			return command{}, err
		}
		layers := make([]domain.Layer, len(parsed))
		for i, p := range parsed {
			layers[i] = p.layer
		}
		margin, err := resolveMargin(query, nil, parsed)
		if err != nil {
			return command{}, err
		}
		return command{Multi: true, Bundle: domain.Bundle{Layers: layers, Margin: margin}}, nil
	}

	// Probe keys only to decide which contract handles the document.
	var probe map[string]json.RawMessage
	if err := strictUnmarshal(raw, &probe); err != nil {
		return command{}, err
	}
	layerKey := ""
	for k := range probe {
		if canon, ok := envelopeAliases[normKey(k)]; ok && canon == "Layers" {
			layerKey = k
			break
		}
	}
	if layerKey == "" {
		// Exact legacy contract: strict decoding into domain.Request.
		var req domain.Request
		if err := strictUnmarshal(raw, &req); err != nil {
			return command{}, err
		}
		return command{Single: req}, nil
	}

	// Layered document: alias-tolerant strict parsing.
	fields, err := collect(probe, envelopeAliases)
	if err != nil {
		return command{}, err
	}
	layersRaw := fields["Layers"]
	parsed, err := parseLayersValue(layersRaw)
	if err != nil {
		return command{}, err
	}

	// Envelope scalar defaults for fields omitted by individual layers.
	def := layerScalars{}
	if err := decodeLayerScalars(fields, &def); err != nil {
		return command{}, err
	}
	layers := make([]domain.Layer, len(parsed))
	for i := range parsed {
		applyDefaults(&parsed[i], fields, def)
		layers[i] = parsed[i].layer
	}

	margin, err := resolveMargin(query, fields, parsed)
	if err != nil {
		return command{}, err
	}
	return command{Multi: true, Bundle: domain.Bundle{Layers: layers, Margin: margin}}, nil
}

func strictUnmarshal(raw []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		if err == nil {
			return errors.New("expected exactly one JSON value")
		}
		return err
	}
	return nil
}

// normKey canonicalizes a field spelling: lowercase without separators.
func normKey(k string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(k) {
		switch r {
		case '_', '-', ' ', '.':
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// aliasTable maps every accepted spelling to one canonical field name.
type aliasTable map[string]string

func table(canonical string, aliases ...string) aliasTable {
	t := aliasTable{normKey(canonical): canonical}
	for _, a := range aliases {
		t[normKey(a)] = canonical
	}
	return t
}

var envelopeAliases = mergeTables(
	table("WAV", "Wav", "Audio", "AudioWAV", "Data", "Source", "SourceWAV", "Base64"),
	table("Start", "StartWindow", "StartRange", "InPoint"),
	table("End", "EndWindow", "EndRange", "OutPoint"),
	table("MinPeriod", "MinPeriodFrames", "PeriodMin", "MinCycle"),
	table("MaxPeriod", "MaxPeriodFrames", "PeriodMax", "MaxCycle"),
	table("Fade", "FadeFrames", "Overlap", "OverlapFrames", "Crossfade", "CrossfadeFrames"),
	table("Context", "ContextFrames", "CompareWindow", "ComparisonWindow", "Compare", "Comparison"),
	table("TargetPeak", "Target", "PeakTarget"),
	table("Marker", "MarkerFrame", "SyncMarker", "Sync", "SyncFrame", "Anchor", "AnchorFrame", "Cue", "CuePoint", "Reference", "ReferenceFrame", "Frame"),
	table("Layers", "Layer", "LayerRequest", "Requests", "LayerRequests", "Tracks", "Track", "Stems", "Stem", "Inputs", "Items", "Sources", "Sounds", "Wavs", "Files", "Parts"),
	table("Margin", "Headroom", "MixMargin", "SumMargin", "MarginLimit", "MarginPCM", "PCMMargin",
		"MaxSum", "MaxAbsSum", "SumLimit", "SumCeiling", "Limit", "Ceiling", "MaxPeak",
		"PeakLimit", "MixPeakLimit", "AllowedPeak", "ClipMargin", "ClipLimit", "ClipBudget", "Budget"),
)

var layerAliases = mergeTables(
	table("WAV", "Wav", "Audio", "AudioWAV", "Data", "Source", "SourceWAV", "Base64"),
	table("Start", "StartWindow", "StartRange", "InPoint"),
	table("End", "EndWindow", "EndRange", "OutPoint"),
	table("MinPeriod", "MinPeriodFrames", "PeriodMin", "MinCycle"),
	table("MaxPeriod", "MaxPeriodFrames", "PeriodMax", "MaxCycle"),
	table("Fade", "FadeFrames", "Overlap", "OverlapFrames", "Crossfade", "CrossfadeFrames"),
	table("Context", "ContextFrames", "CompareWindow", "ComparisonWindow", "Compare", "Comparison"),
	table("Marker", "MarkerFrame", "SyncMarker", "Sync", "SyncPoint", "SyncOffset", "SyncFrame", "Anchor", "AnchorFrame", "Cue", "CuePoint", "Reference", "ReferenceFrame", "Frame"),
	table("TargetPeak", "Target", "PeakTarget"),
	table("Margin", "Headroom", "MixMargin", "SumMargin", "MarginLimit", "MarginPCM", "PCMMargin",
		"MaxSum", "MaxAbsSum", "SumLimit", "SumCeiling", "Limit", "Ceiling", "MaxPeak",
		"PeakLimit", "MixPeakLimit", "AllowedPeak", "ClipMargin", "ClipLimit", "ClipBudget", "Budget"),
)

var windowAliases = mergeTables(
	table("First", "Lo", "Low", "Min", "From", "Begin", "Beginning", "Start", "Index"),
	table("Last", "Hi", "High", "Max", "To", "End", "Finish", "Stop"),
)

func mergeTables(tables ...aliasTable) aliasTable {
	out := aliasTable{}
	for _, t := range tables {
		for k, v := range t {
			out[k] = v
		}
	}
	return out
}

// collect rewrites raw object fields to canonical names, rejecting unknown or
// ambiguously repeated aliases.
func collect(raw map[string]json.RawMessage, aliases aliasTable) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	seen := map[string]string{} // canonical -> original key
	for key, val := range raw {
		canon, ok := aliases[normKey(key)]
		if !ok {
			return nil, fmt.Errorf("unknown field %q", key)
		}
		if prior, dup := seen[canon]; dup && prior != key {
			return nil, fmt.Errorf("fields %q and %q are aliases of each other", prior, key)
		}
		seen[canon] = key
		out[canon] = val
	}
	return out, nil
}

// parsedLayer keeps the decoded layer plus which scalar fields were present.
type parsedLayer struct {
	layer   domain.Layer
	present map[string]bool
	margin  *int
}

func parseLayerArray(raw []byte) ([]parsedLayer, error) {
	var items []json.RawMessage
	if err := strictUnmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]parsedLayer, 0, len(items))
	for i, item := range items {
		p, err := parseLayer(item)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", i, err)
		}
		out = append(out, p)
	}
	return out, nil
}

func parseLayersValue(raw json.RawMessage) ([]parsedLayer, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		// Perhaps a single layer object was provided instead of an array.
		var one json.RawMessage
		if err2 := json.Unmarshal(raw, &one); err2 != nil {
			return nil, err
		}
		items = []json.RawMessage{one}
	}
	out := make([]parsedLayer, 0, len(items))
	for i, item := range items {
		p, err := parseLayer(item)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", i, err)
		}
		out = append(out, p)
	}
	return out, nil
}

func parseLayer(raw json.RawMessage) (parsedLayer, error) {
	var p parsedLayer
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return p, err
	}
	fields, err := collect(obj, layerAliases)
	if err != nil {
		return p, err
	}
	p.present = map[string]bool{}
	for k := range fields {
		p.present[k] = true
	}
	l := &p.layer
	if v, ok := fields["WAV"]; ok {
		if err := json.Unmarshal(v, &l.WAV); err != nil {
			return p, err
		}
	}
	if v, ok := fields["Start"]; ok {
		if l.Start, err = parseWindow(v); err != nil {
			return p, fmt.Errorf("Start: %w", err)
		}
	}
	if v, ok := fields["End"]; ok {
		if l.End, err = parseWindow(v); err != nil {
			return p, fmt.Errorf("End: %w", err)
		}
	}
	ints := []struct {
		name string
		dst  *int
	}{
		{"MinPeriod", &l.MinPeriod}, {"MaxPeriod", &l.MaxPeriod},
		{"Fade", &l.Fade}, {"Context", &l.Context}, {"Marker", &l.Marker},
	}
	for _, spec := range ints {
		if v, ok := fields[spec.name]; ok {
			if err := json.Unmarshal(v, spec.dst); err != nil {
				return p, fmt.Errorf("%s: %w", spec.name, err)
			}
		}
	}
	if v, ok := fields["TargetPeak"]; ok {
		_ = json.Unmarshal(v, &l.TargetPeak) // accepted but ignored for bundles
	}
	if v, ok := fields["Margin"]; ok {
		var m int
		if err := json.Unmarshal(v, &m); err != nil {
			return p, fmt.Errorf("Margin: %w", err)
		}
		p.margin = &m
	}
	return p, nil
}

func parseWindow(raw json.RawMessage) (domain.Window, error) {
	// Also accept a plain [first,last] array.
	var pair []int
	if err := json.Unmarshal(raw, &pair); err == nil && len(pair) == 2 {
		return domain.Window{First: pair[0], Last: pair[1]}, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return domain.Window{}, err
	}
	fields, err := collect(obj, windowAliases)
	if err != nil {
		return domain.Window{}, err
	}
	var w domain.Window
	if v, ok := fields["First"]; ok {
		if err := json.Unmarshal(v, &w.First); err != nil {
			return w, err
		}
	}
	if v, ok := fields["Last"]; ok {
		if err := json.Unmarshal(v, &w.Last); err != nil {
			return w, err
		}
	}
	return w, nil
}

// layerScalars tracks which envelope scalar fields were explicitly present so
// zero values (Fade=0) still act as defaults.
type layerScalars struct {
	hasMin, hasMax, hasFade, hasContext, hasTarget bool
	min, max, fade, context                        int
	target                                         float64
}

func decodeLayerScalars(fields map[string]json.RawMessage, d *layerScalars) error {
	get := func(name string, dst any) (bool, error) {
		v, ok := fields[name]
		if !ok {
			return false, nil
		}
		return true, json.Unmarshal(v, dst)
	}
	var err error
	if d.hasMin, err = get("MinPeriod", &d.min); err != nil {
		return err
	}
	if d.hasMax, err = get("MaxPeriod", &d.max); err != nil {
		return err
	}
	if d.hasFade, err = get("Fade", &d.fade); err != nil {
		return err
	}
	if d.hasContext, err = get("Context", &d.context); err != nil {
		return err
	}
	if d.hasTarget, err = get("TargetPeak", &d.target); err != nil {
		return err
	}
	return nil
}

// applyDefaults fills scalar fields that the layer document omitted from
// envelope-level defaults. Fields explicitly present in the layer always win
// (including Fade=0).
func applyDefaults(p *parsedLayer, envelope map[string]json.RawMessage, d layerScalars) {
	l := &p.layer
	if !p.present["MinPeriod"] && d.hasMin {
		l.MinPeriod = d.min
	}
	if !p.present["MaxPeriod"] && d.hasMax {
		l.MaxPeriod = d.max
	}
	if !p.present["Fade"] && d.hasFade {
		l.Fade = d.fade
	}
	if !p.present["Context"] && d.hasContext {
		l.Context = d.context
	}
	if !p.present["TargetPeak"] && d.hasTarget {
		l.TargetPeak = d.target
	}
}

// resolveMargin chooses ?margin= first, then the envelope Margin, then a
// Margin carried by a layer object, finally defaulting to the full symmetric
// 16-bit bound.
func resolveMargin(query map[string][]string, fields map[string]json.RawMessage, layers []parsedLayer) (int, error) {
	for _, key := range []string{"margin", "Margin", "headroom", "limit"} {
		if vs, ok := query[key]; ok && len(vs) > 0 {
			return parseIntStrict(vs[0])
		}
	}
	if fields != nil {
		if v, ok := fields["Margin"]; ok {
			var margin int
			if err := json.Unmarshal(v, &margin); err != nil {
				return 0, fmt.Errorf("Margin: %w", err)
			}
			return margin, nil
		}
	}
	for _, p := range layers {
		if p.margin != nil {
			return *p.margin, nil
		}
	}
	return 32767, nil
}

func parseIntStrict(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	if err != nil {
		return 0, err
	}
	return n, nil
}
