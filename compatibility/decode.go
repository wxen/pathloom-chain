package compatibility

import (
	"bytes"
	"encoding/json"
	"io"
)

// Decode reads a bounded snapshot. Duplicate keys, extra fields, alternate
// casing and additional JSON values are errors. No input is echoed on failure.
func Decode(input io.Reader) (Snapshot, error) {
	const limit = 4096
	buf, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil || len(buf) > limit {
		return Snapshot{}, ErrSnapshot
	}
	fields := object(buf)
	var result Snapshot
	if len(fields) != 6 || json.Unmarshal(fields["schema"], &result.Schema) != nil ||
		json.Unmarshal(fields["checked"], &result.Checked) != nil ||
		json.Unmarshal(fields["access"], &result.Access) != nil ||
		json.Unmarshal(fields["exit"], &result.Exit) != nil ||
		json.Unmarshal(fields["service"], &result.Service) != nil {
		return Snapshot{}, ErrSnapshot
	}
	checks := object(fields["checks"])
	if checks == nil {
		return Snapshot{}, ErrSnapshot
	}
	result.Checks = make(map[string]string, len(checks))
	for key, raw := range checks {
		var state string
		if json.Unmarshal(raw, &state) != nil || state == "" {
			return Snapshot{}, ErrSnapshot
		}
		result.Checks[key] = state
	}
	return result, nil
}

func object(buf []byte) map[string]json.RawMessage {
	decoder := json.NewDecoder(bytes.NewReader(buf))
	if tok, err := decoder.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		key, isString := token.(string)
		if err != nil || !isString || fields[key] != nil {
			return nil
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil
		}
		fields[key] = value
	}
	if tok, err := decoder.Token(); err != nil || tok != json.Delim('}') {
		return nil
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil
	}
	return fields
}
