package format

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// ---------------------------------------------------------------------
// test helpers
// ---------------------------------------------------------------------

// testJSONPalette — фиксированная палитра для тестов, чтобы не зависеть от theme.
func testJSONPalette() JSONPalette {
	return JSONPalette{
		Key:  "#00ff00",
		Str:  "#00ffff",
		Num:  "#0000ff",
		Lit:  "#ff0000",
		Punc: "#cccccc",
	}
}

// ansiRe matches CSI color sequences like \x1b[38;2;...m or \x1b[0m.
var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// stripANSI removes ANSI color sequences so visible text can be compared.
func stripANSI(s string) string {
	return ansiRe.ReplaceAllString(s, "")
}

// ---------------------------------------------------------------------
// PrettifyJSON
// ---------------------------------------------------------------------

func TestPrettifyJSON(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "simple object",
			in:   `{"a":1,"b":2}`,
			want: "{\n  \"a\": 1,\n  \"b\": 2\n}",
		},
		{
			name: "nested",
			in:   `{"a":{"b":[1,2,3]}}`,
			want: "{\n  \"a\": {\n    \"b\": [\n      1,\n      2,\n      3\n    ]\n  }\n}",
		},
		{
			name: "array",
			in:   `[1,2,3]`,
			want: "[\n  1,\n  2,\n  3\n]",
		},
		{
			name: "no html escaping",
			in:   `{"html":"<b>&</b>"}`,
			want: "{\n  \"html\": \"<b>&</b>\"\n}",
		},
		{
			name: "not json — returned as is",
			in:   `not json at all`,
			want: `not json at all`,
		},
		{
			name: "empty — returned as is",
			in:   ``,
			want: ``,
		},
		{
			name: "already formatted — idempotent",
			in:   "{\n  \"a\": 1\n}",
			want: "{\n  \"a\": 1\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(PrettifyJSON([]byte(tt.in)))
			if got != tt.want {
				t.Errorf("PrettifyJSON(%q) =\n%q\nwant\n%q", tt.in, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------
// IsJSONLine
// ---------------------------------------------------------------------

func TestIsJSONLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"object", `{"a":1}`, true},
		{"array", `[1,2,3]`, true},
		{"string", `"hello"`, true},
		{"number", `42`, true},
		{"negative number", `-1`, true},
		{"true", `true`, true},
		{"false", `false`, true},
		{"null", `null`, true},
		{"empty", ``, false},
		{"plain text", `hello world`, false},
		{"starts with letter", `abc`, false},
		{"leading space", ` {"a":1}`, false},
		{"closing brace only", `}`, true},
		{"closing bracket only", `]`, true},
		{"true-ish word", `trueish`, true},
		{"null-ish word", `nullable`, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsJSONLine(tt.in); got != tt.want {
				t.Errorf("IsJSONLine(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------
// HighlightJSONLine
// ---------------------------------------------------------------------

func TestHighlightJSONLine_PreservesVisibleText(t *testing.T) {
	in := `  "name": "value", "count": 42, "ok": true, "bad": false, "missing": null`
	got := stripANSI(HighlightJSONLine(in, testJSONPalette()))
	if got != in {
		t.Errorf("visible text changed after highlighting.\n got: %q\nwant: %q", got, in)
	}
}

func TestHighlightJSONLine_KeyVsStringDistinction(t *testing.T) {
	in := `{"name": "value", "nested": {"k": "v"}}`
	got := stripANSI(HighlightJSONLine(in, testJSONPalette()))
	if got != in {
		t.Errorf("visible text changed after highlighting.\n got: %q\nwant: %q", got, in)
	}
}

func TestHighlightJSONLine_EscapedQuotesInString(t *testing.T) {
	in := `"he said \"hi\""`
	got := stripANSI(HighlightJSONLine(in, testJSONPalette()))
	if got != in {
		t.Errorf("escaped quotes not preserved.\n got: %q\nwant: %q", got, in)
	}
}

func TestHighlightJSONLine_NumbersWithExponent(t *testing.T) {
	in := `-1.5e-10`
	got := stripANSI(HighlightJSONLine(in, testJSONPalette()))
	if got != in {
		t.Errorf("exponent number not preserved.\n got: %q\nwant: %q", got, in)
	}
}

func TestHighlightJSONLine_UnterminatedString(t *testing.T) {
	in := `"unterminated`
	got := stripANSI(HighlightJSONLine(in, testJSONPalette()))
	if got != in {
		t.Errorf("visible text changed on unterminated string.\n got: %q\nwant: %q", got, in)
	}
}

// ---------------------------------------------------------------------
// HighlightMixedContent
// ---------------------------------------------------------------------

func TestHighlightMixedContent_LeavesPlainLinesUntouched(t *testing.T) {
	in := "connected to nats\nsome plain log line"
	got := HighlightMixedContent(in, testJSONPalette())
	if got != in {
		t.Errorf("plain (non-JSON) lines were modified.\n got: %q\nwant: %q", got, in)
	}
}

func TestHighlightMixedContent_TimestampLineIsTreatedAsJSONLike(t *testing.T) {
	in := "2024-01-01T00:00:00Z connected to nats"
	got := stripANSI(HighlightMixedContent(in, testJSONPalette()))
	if got != in {
		t.Errorf("visible text changed for timestamp-like line.\n got: %q\nwant: %q", got, in)
	}
}

func TestHighlightMixedContent_HighlightsOnlyJSONLines(t *testing.T) {
	// Явно включаем цвет на стили (терминал)
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	in := "plain prefix line\n{\"a\": 1}\nanother plain line"
	got := HighlightMixedContent(in, testJSONPalette())
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %v", len(lines), lines)
	}
	if lines[0] != "plain prefix line" {
		t.Errorf("first plain line changed: %q", lines[0])
	}
	if lines[2] != "another plain line" {
		t.Errorf("third plain line changed: %q", lines[2])
	}
	if stripANSI(lines[1]) != `{"a": 1}` {
		t.Errorf("json line visible text changed: %q", stripANSI(lines[1]))
	}
	if lines[1] == `{"a": 1}` {
		t.Errorf("expected JSON line to contain styling codes, got raw: %q", lines[1])
	}
}

func TestHighlightMixedContent_LeadingWhitespaceStillDetected(t *testing.T) {
	in := `    {"indented": true}`
	got := HighlightMixedContent(in, testJSONPalette())
	if stripANSI(got) != in {
		t.Errorf("indented JSON line visible text changed.\n got: %q\nwant: %q", stripANSI(got), in)
	}
}

func TestHighlightMixedContent_EmptyInput(t *testing.T) {
	if got := HighlightMixedContent("", testJSONPalette()); got != "" {
		t.Errorf("expected empty output for empty input, got %q", got)
	}
}
