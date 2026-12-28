package wrapdelegate

import (
	"testing"

	"lazynats/internal/ui/theme"
)

func TestHeight(t *testing.T) {
	th := theme.Default()
	if got := New(th, false).Height(); got != 2 {
		t.Errorf("Height() = %d, want 2", got)
	}
	if got := New(th, true).Height(); got != 3 {
		t.Errorf("Height() with desc = %d, want 3", got)
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		name, in      string
		first, second string
		cut           bool
	}{
		{"empty", "", "", "", false},
		{"short", "abc", "abc", "", false},
		{"two lines", "abcdefg", "abcde", "fg", false},
		{"cut middle", "abcdefghijklmnop", "abcde", "mnop", true},
		{"wide runes", "界界界界", "界界", "界界", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := []rune(tt.in)
			end, start, cut := wrap(r, 5)
			first, second := string(r[:end]), string(r[start:])
			if first != tt.first || second != tt.second || cut != tt.cut {
				t.Errorf("wrap() = %q, %q, %v; want %q, %q, %v",
					first, second, cut, tt.first, tt.second, tt.cut)
			}
		})
	}
}
