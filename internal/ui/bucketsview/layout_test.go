package bucketsview

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"

	"lazynats/internal/ui/theme"
)

// Panels are stacked in a narrow terminal and side by side in a wide one.
func TestViewLayout(t *testing.T) {
	const height = 30
	for width, stacked := range map[int]bool{40: true, 100: false} {
		m := New(nil, theme.Default())
		m.SetSize(width, height)
		out := m.View()

		// Stacked panels have their titles on different lines.
		sameLine := slices.ContainsFunc(strings.Split(out, "\n"), func(line string) bool {
			return strings.Contains(line, "Buckets") && strings.Contains(line, "Keys")
		})
		assert.Equal(t, stacked, !sameLine, "width %d", width)
		assert.LessOrEqual(t, lipgloss.Width(out), width, "width %d", width)
		assert.LessOrEqual(t, lipgloss.Height(out), height, "width %d", width)
	}
}
