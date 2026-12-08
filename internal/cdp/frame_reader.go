package cdp

import (
	"bytes"
	"io"
)

type frameReader struct {
	source  io.Reader
	pending []byte
	chunk   []byte
	scanned int
}

func newFrameReader(source io.Reader) *frameReader {
	return &frameReader{source: source, chunk: make([]byte, readBufferBytes)}
}

func (f *frameReader) next() ([]byte, error) {
	for {
		if index := bytes.IndexByte(f.pending[f.scanned:], 0); index >= 0 {
			end := f.scanned + index
			if end > MaxMessageBytes {
				return nil, ErrMessageTooLarge
			}
			frame := bytes.Clone(f.pending[:end])
			f.pending = append(f.pending[:0], f.pending[end+1:]...)
			f.scanned = 0
			return frame, nil
		}
		f.scanned = len(f.pending)
		if len(f.pending) > MaxMessageBytes {
			return nil, ErrMessageTooLarge
		}
		count, err := f.source.Read(f.chunk)
		f.pending = append(f.pending, f.chunk[:count]...)
		if count == 0 && err != nil {
			return nil, ErrClosed
		}
	}
}
