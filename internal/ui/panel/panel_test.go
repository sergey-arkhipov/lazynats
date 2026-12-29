package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

var frame = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1)

func TestSplit(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		want          Layout
	}{
		{"horizontal", 90, 30, Layout{LeftW: 20, LeftH: 28, RightW: 62, RightH: 28}},
		{"max left", 300, 30, Layout{LeftW: 50, LeftH: 28, RightW: 242, RightH: 28}},
		{"vertical", 30, 40, Layout{Vertical: true, LeftW: 26, LeftH: 18, RightW: 26, RightH: 18}},
		{"tiny", 2, 2, Layout{Vertical: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Split(frame, tt.width, tt.height); got != tt.want {
				t.Errorf("Split() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Right border must not depend on the content length.
func TestRenderKeepsSize(t *testing.T) {
	l := Split(frame, 90, 30)
	contents := map[string]string{
		"empty": "",
		"short": "a",
		"long":  strings.Repeat("x", 500),
		"tall":  strings.Repeat("line\n", 100),
		"wide":  strings.Repeat("界", 100),
	}
	for name, c := range contents {
		t.Run(name, func(t *testing.T) {
			out := l.Render(frame, frame, c, c)
			if w, h := lipgloss.Width(out), lipgloss.Height(out); w != 90 || h != 30 {
				t.Errorf("size = %dx%d, want 90x30", w, h)
			}
		})
	}
}
