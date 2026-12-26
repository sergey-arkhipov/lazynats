package format

import (
	"bytes"
	"encoding/json"
	"strings"
)

// PrettifyJSON formats JSON with 2-space indent.
// Returns the input unchanged if it is not valid JSON.
func PrettifyJSON(b []byte) []byte {
	var data any
	if err := json.Unmarshal(b, &data); err != nil {
		return b
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return b
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

// IsJSONLine reports whether s starts like a JSON value
// (object, array, string, number, true/false/null).
// It is a cheap heuristic, not a full parse.
func IsJSONLine(s string) bool {
	if len(s) == 0 {
		return false
	}
	switch s[0] {
	case '{', '[', '"', '}', ']':
		return true
	}
	if (s[0] >= '0' && s[0] <= '9') || s[0] == '-' {
		return true
	}
	if strings.HasPrefix(s, "true") || strings.HasPrefix(s, "false") || strings.HasPrefix(s, "null") {
		return true
	}
	return false
}
