package format

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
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

// HighlightMixedContent applies HighlightJSONLine to every line that
// looks like JSON (see IsJSONLine). Non-JSON lines are preserved as-is.
func HighlightMixedContent(input string, p JSONPalette) string {
	lines := strings.Split(input, "\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if IsJSONLine(trimmed) {
			lines[i] = HighlightJSONLine(line, p)
		}
	}
	return strings.Join(lines, "\n")
}

// JSONPalette holds the colors used by HighlightJSONLine.
// Callers typically fill it from theme.Palette.
type JSONPalette struct {
	Key  string
	Str  string
	Num  string
	Lit  string
	Punc string
}

// HighlightJSONLine syntax-highlights a single JSON line.
func HighlightJSONLine(line string, p JSONPalette) string {
	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Key))
	strStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Str))
	numStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Num))
	litStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Lit))
	puncStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Punc))

	var out strings.Builder
	i := 0
	for i < len(line) {
		ch := line[i]
		if ch == ' ' || ch == '\t' {
			out.WriteByte(ch)
			i++
			continue
		}
		if ch == '"' {
			j := i + 1
			for j < len(line) {
				if line[j] == '\\' && j+1 < len(line) {
					j += 2
				} else if line[j] == '"' {
					j++
					break
				} else {
					j++
				}
			}
			token := line[i:j]
			k := j
			for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
				k++
			}
			if k < len(line) && line[k] == ':' {
				out.WriteString(keyStyle.Render(token))
			} else {
				out.WriteString(strStyle.Render(token))
			}
			i = j
			continue
		}
		if (ch >= '0' && ch <= '9') || ch == '-' {
			j := i
			if ch == '-' {
				j++
			}
			for j < len(line) && (unicode.IsDigit(rune(line[j])) || line[j] == '.' || line[j] == 'e' || line[j] == 'E' || line[j] == '+' || line[j] == '-') {
				j++
			}
			out.WriteString(numStyle.Render(line[i:j]))
			i = j
			continue
		}
		if strings.HasPrefix(line[i:], "true") {
			out.WriteString(litStyle.Render("true"))
			i += 4
			continue
		}
		if strings.HasPrefix(line[i:], "false") {
			out.WriteString(litStyle.Render("false"))
			i += 5
			continue
		}
		if strings.HasPrefix(line[i:], "null") {
			out.WriteString(litStyle.Render("null"))
			i += 4
			continue
		}
		out.WriteString(puncStyle.Render(string(ch)))
		i++
	}
	return out.String()
}
