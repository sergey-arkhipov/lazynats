package modal

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/ui/theme"
)

func testPicker(count, cursor int) PickerModel {
	items := make([]PickerItem, count)
	for i := range items {
		items[i] = PickerItem{Title: fmt.Sprintf("server-%d", i), Detail: fmt.Sprintf("nats://host-%d", i)}
	}
	return NewPicker(theme.Default(), "Connections", items, cursor)
}

func TestPickerNavigation(t *testing.T) {
	up, down := tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyDown}
	tests := []struct {
		name  string
		start int
		key   tea.KeyMsg
		want  int
	}{
		{"j moves down", 0, runeKey('j'), 1},
		{"down moves down", 0, down, 1},
		{"stops at the last item", 2, down, 2},
		{"k moves up", 2, runeKey('k'), 1},
		{"up moves up", 2, up, 1},
		{"stops at the first item", 0, up, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, cmd := testPicker(3, tt.start).Update(tt.key)

			assert.Equal(t, tt.want, m.cursor)
			assert.Nil(t, cmd)
		})
	}
}

func TestPickerAnswers(t *testing.T) {
	tests := []struct {
		name string
		key  tea.KeyMsg
		want tea.Msg
	}{
		{"enter selects", tea.KeyMsg{Type: tea.KeyEnter}, PickerSelectedMsg{Index: 1}},
		{"n asks for a new item", runeKey('n'), PickerNewMsg{}},
		{"esc cancels", tea.KeyMsg{Type: tea.KeyEsc}, PickerCancelledMsg{}},
		{"q cancels", runeKey('q'), PickerCancelledMsg{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, cmd := testPicker(3, 1).Update(tt.key)

			require.NotNil(t, cmd)
			assert.Equal(t, tt.want, cmd())
		})
	}
}

func TestPickerIgnoresOtherMessages(t *testing.T) {
	for _, msg := range []tea.Msg{runeKey('x'), tea.WindowSizeMsg{Width: 10}} {
		m, cmd := testPicker(3, 1).Update(msg)

		assert.Equal(t, 1, m.cursor)
		assert.Nil(t, cmd)
	}
}

func TestPickerView(t *testing.T) {
	m := testPicker(3, 1)
	m.items[2].Current = true

	out := stripANSI(m.View())

	assert.Contains(t, out, "Connections")
	assert.Contains(t, out, "> server-1")
	assert.Contains(t, out, "server-2 (current)")
	assert.Contains(t, out, "nats://host-0")
}

// Only the items around the cursor are shown when the screen is too short.
func TestPickerViewScrolls(t *testing.T) {
	const height = 10 // room for two items
	m := testPicker(10, 5)
	m.SetSize(80, height)

	out := stripANSI(m.View())

	assert.Contains(t, out, "server-4")
	assert.Contains(t, out, "> server-5")
	assert.NotContains(t, out, "server-3")
	assert.NotContains(t, out, "server-6")
	assert.LessOrEqual(t, lipgloss.Height(out), height)
}
