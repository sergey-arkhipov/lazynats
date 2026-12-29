package format

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// YAMLToJSON converts a YAML object or array to compact JSON.
// Scalars (plain strings, numbers, etc.) are returned unchanged.
func YAMLToJSON(s string) (string, error) {
	var v any
	if err := yaml.Unmarshal([]byte(s), &v); err != nil {
		return "", fmt.Errorf("invalid value: %w", err)
	}

	switch v.(type) {
	case map[string]any, map[any]any, []any:
	default:
		return s, nil
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // как в PrettifyJSON: <, > и & остаются как есть
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("cannot convert to JSON: %w", err)
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
