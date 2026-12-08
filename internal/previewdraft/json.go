package previewdraft

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

const maxDocumentDepth = 32

var errMalformed = errors.New("preview blueprint draft source is malformed")

func decodeJSON(raw []byte) (any, error) {
	scanner := json.NewDecoder(bytes.NewReader(raw))
	depth := 0
	for {
		token, err := scanner.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errMalformed
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			depth++
			if depth > maxDocumentDepth {
				return nil, ErrLimit
			}
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, errMalformed
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errMalformed
	}
	return value, nil
}
