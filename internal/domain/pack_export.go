package domain

import "encoding/json"

const PackFilename = "variant-pack.zip"

// BuildPack runs the full variant-pack pipeline on one recording and returns
// the ZIP archive bytes. Single builds keep using Build unchanged.
func BuildPack(req PackRequest) ([]byte, error) {
	source, err := decode(req.WAV)
	if err != nil {
		return nil, err
	}
	if err := validatePack(req, source.Size); err != nil {
		return nil, err
	}
	all, err := buildVariants(source, req.Regions, req)
	if err != nil {
		return nil, err
	}
	choice, err := selectPack(all, req)
	if err != nil {
		return nil, err
	}
	frames, _, ok := quantizePack(choice.variants, choice.gains)
	if !ok {
		return nil, errPackUnstable
	}
	gaps := seamGaps(choice.variants, frames)
	metadata, err := json.MarshalIndent(describePack(source, choice, req, frames, gaps), "", "  ")
	if err != nil {
		return nil, err
	}
	return packVariantArchive(metadata, choice, frames)
}

// seamGaps reports the worst per-channel absolute PCM difference for every
// ordered end-to-start pair, including a variant joined to itself.
func seamGaps(variants []*variant, frames [][]int16) [][]int {
	ch := variants[0].clip.Format.Channels
	gaps := make([][]int, len(variants))
	for i, tail := range frames {
		gaps[i] = make([]int, len(variants))
		for j, head := range frames {
			worst := 0
			for c := range ch {
				worst = max(worst, abs16(tail[(len(tail)-ch)+c]-head[c]))
			}
			gaps[i][j] = worst
		}
	}
	return gaps
}
