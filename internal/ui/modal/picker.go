package modal

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"lazynats/internal/ui/theme"
)

// PickerSelectedMsg is sent when an item is chosen.
type PickerSelectedMsg struct{ Index int }

// PickerNewMsg is sent when the user wants to enter a new item.
type PickerNewMsg struct{}

// PickerCancelledMsg is sent by Esc.
type PickerCancelledMsg struct{}

// PickerItem is one row of the picker.
type PickerItem struct {
	Title   string
	Detail  string
	Current bool
}

// pickerChrome is the number of rows used by everything except the items.
const pickerChrome = 6

// PickerModel is a dialog for choosing one item from a list.
type PickerModel struct {
	theme  theme.Theme
	title  string
	items  []PickerItem
	cursor int

	width, height int
}

// NewPicker creates a picker with the cursor on the given item.
func NewPicker(th theme.Theme, title string, items []PickerItem, cursor int) PickerModel {
	return PickerModel{theme: th, title: title, items: items, cursor: cursor}
}

// SetSize sets the size of the screen on which the dialog is centered.
func (m *PickerModel) SetSize(width, height int) { m.width, m.height = width, height }

// Update handles navigation and selection.
func (m PickerModel) Update(msg tea.Msg) (PickerModel, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "j", "down":
		m.cursor = min(m.cursor+1, len(m.items)-1)
	case "k", "up":
		m.cursor = max(m.cursor-1, 0)
	case "enter":
		index := m.cursor
		return m, func() tea.Msg { return PickerSelectedMsg{Index: index} }
	case "n":
		return m, func() tea.Msg { return PickerNewMsg{} }
	case "esc", "q":
		return m, func() tea.Msg { return PickerCancelledMsg{} }
	}
	return m, nil
}

// View renders the dialog, scrolling if the items do not fit on screen.
func (m PickerModel) View() string {
	th := m.theme

	// Each item takes two rows.
	visible := len(m.items)
	if m.height > 0 {
		visible = max((m.height-pickerChrome)/2, 1)
	}
	first := max(m.cursor-visible+1, 0)
	last := min(first+visible, len(m.items))

	line := lipgloss.NewStyle().MaxWidth(56)
	rows := []string{th.Title.Render(m.title), ""}
	for i := first; i < last; i++ {
		it := m.items[i]
		marker, style := "  ", th.Base
		if i == m.cursor {
			marker, style = "> ", th.Title
		}
		title := it.Title
		if it.Current {
			title += " (current)"
		}
		rows = append(rows,
			line.Render(style.Render(marker+title)),
			line.Render(th.Muted.Render("  "+it.Detail)))
	}
	rows = append(rows, "", th.Muted.Render("enter — connect · n — new URL · esc — cancel"))

	box := th.PanelBorderOn.Width(60).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
