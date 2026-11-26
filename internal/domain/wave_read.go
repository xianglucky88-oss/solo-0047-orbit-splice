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

// decodeBackupWAV uses the same RIFF/PCM16 parser but does not impose the
// loop-source minimum of four frames: alignment itself requires two intact
// overlapping main frames.
func decodeBackupWAV(src []byte) (Signal, error) {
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
	return pcmMinFrames(chunks.data, format, 1)
}
