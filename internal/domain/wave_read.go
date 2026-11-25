package domain

func decode(src []byte) (Signal, error) {
	if err := riff(src); err != nil {
		return Signal{}, err
	}
	chunks, err := scanChunks(src)
	if err != nil {
		return Signal{}, err
	}
	format, err := readFormat(chunks.format)
	if err != nil {
		return Signal{}, err
	}
	return pcm(chunks.data, format)
}
