package format

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestStripEmojiSelector(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"no selector", "hello", "hello"},
		{"heart with selector", "❤️", "❤"},
		{"heart without selector", "❤", "❤"},
		{"multiple", "❤️👍️", "❤👍"},
		{"mixed text", "a❤️b", "a❤b"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripEmojiSelector(tt.in); got != tt.want {
				t.Errorf("StripEmojiSelector(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestHardWrap(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{
			name:  "width <= 0 returns input",
			in:    "hello world",
			width: 0,
			want:  "hello world",
		},
		{
			name:  "fits — unchanged",
			in:    "hello",
			width: 10,
			want:  "hello",
		},
		{
			name:  "word wrap on spaces",
			in:    "hello world",
			width: 5,
			want:  "hello\nworld",
		},
		{
			name:  "long token forced break",
			in:    "abcdefghij",
			width: 4,
			want:  "abcd\nefgh\nij",
		},
		{
			name:  "subject with dots",
			in:    "foo.bar.baz.qux",
			width: 8,
			want:  "foo.bar.\nbaz.qux",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HardWrap(tt.in, tt.width)
			if got != tt.want {
				t.Errorf("HardWrap(%q, %d) =\n%q\nwant\n%q", tt.in, tt.width, got, tt.want)
			}
		})
	}
}

func TestHardWrapNoLineExceedsWidth(t *testing.T) {
	in := "hello world foo.bar.baz.qux " + strings.Repeat("x", 50)
	got := HardWrap(in, 10)
	for i, line := range strings.Split(got, "\n") {
		if w := lipgloss.Width(line); w > 10 {
			t.Errorf("line %d width %d > 10: %q", i, w, line)
		}
	}
}
