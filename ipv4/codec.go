package ipv4

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

// MaxJSON bounds both an imported state and the state the CLI may save.
const MaxJSON = 4 << 20

var ErrJSON = errors.New("expected one bounded JSON object with unique, recognized fields")

// Do not include decoder diagnostics in errors. Extra fields may hold secrets.
func decode[T any](b []byte) (T, error) {
	var zero, result T
	if len(b) > MaxJSON || !utf8.Valid(b) {
		return zero, ErrJSON
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if !uniqueValue(d, 0) {
		return zero, ErrJSON
	}
	if _, err := d.Token(); err != io.EOF {
		return zero, ErrJSON
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&result) != nil {
		return zero, ErrJSON
	}
	return result, nil
}

func uniqueValue(d *json.Decoder, depth int) bool {
	if depth > 10 {
		return false
	}
	t, err := d.Token()
	if err != nil || t == nil {
		return false
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			field, err := d.Token()
			k, ok := field.(string)
			if err != nil || !ok || k == "" || len(k) > 64 || len(k) != utf8.RuneCountInString(k) {
				return false
			}
			k = strings.ToLower(k) // encoding/json also accepts case variants
			if seen[k] || !uniqueValue(d, depth+1) {
				return false
			}
			seen[k] = true
		}
		end, err := d.Token()
		return err == nil && end == json.Delim('}')
	case json.Delim('['):
		if depth == 0 {
			return false
		}
		for d.More() {
			if !uniqueValue(d, depth+1) {
				return false
			}
		}
		end, err := d.Token()
		return err == nil && end == json.Delim(']')
	default:
		return depth > 0
	}
}
