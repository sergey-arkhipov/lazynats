package format

import (
	"testing"
)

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
// isJSONLine
// ---------------------------------------------------------------------

func TestIsJSONLine(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"empty", "", false},
		{"object open", `{"a":1}`, true},
		{"array open", `[1,2,3]`, true},
		{"string", `"hello"`, true},
		{"object close only", `}`, true},
		{"array close only", `]`, true},
		{"positive int", `42`, true},
		{"negative int", `-42`, true},
		{"float", `3.14`, true},
		{"true literal", `true`, true},
		{"false literal", `false`, true},
		{"null literal", `null`, true},
		{"plain word", `hello`, false},
		{"plain sentence", `just some log line`, false},
		{"word starting with t but not true", `testing`, false},
		{"word starting with f but not false", `foobar`, false},
		{"word starting with n but not null", `nothing`, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IsJSONLine(c.in); got != c.want {
				t.Errorf("isJSONLine(%q) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}
