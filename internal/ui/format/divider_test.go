package format

import "testing"

// ---------------------------------------------------------------------
// dividerLine
// ---------------------------------------------------------------------

func TestDividerLine(t *testing.T) {
	cases := []struct {
		width int
		want  int
	}{
		{10, 10},
		{1, 1},
		{0, 1},
		{-5, 1},
	}
	for _, c := range cases {
		got := DividerLine(c.width)
		if len(got) != c.want {
			t.Errorf("dividerLine(%d) length = %d, want %d", c.width, len(got), c.want)
		}
		for _, ch := range got {
			if ch != '-' {
				t.Errorf("dividerLine(%d) contains non-'-' rune: %q", c.width, got)
				break
			}
		}
	}
}
