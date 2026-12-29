// Package wrapdelegate is a list delegate that wraps long titles onto two
// lines, cutting out the middle if they still do not fit.
package wrapdelegate

import (
	"fmt"
	"io"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"lazynats/internal/ui/theme"
)

// Delegate renders list.DefaultItem values.
type Delegate struct {
	styles   list.DefaultItemStyles
	showDesc bool
}

// New creates a delegate; showDesc adds a description line under the title.
func New(th theme.Theme, showDesc bool) Delegate {
	s := list.NewDefaultItemStyles()
	s.SelectedTitle = s.SelectedTitle.
		Foreground(lipgloss.Color(th.Palette.SelectionFg)).
		BorderForeground(lipgloss.Color(th.Palette.BorderFocus))
	s.SelectedDesc = s.SelectedDesc.
		Foreground(lipgloss.Color(th.Palette.Muted)).
		BorderForeground(lipgloss.Color(th.Palette.BorderFocus))
	s.FilterMatch = th.FilterMatch
	return Delegate{styles: s, showDesc: showDesc}
}

// Height implements list.ItemDelegate.
func (d Delegate) Height() int {
	if d.showDesc {
		return 3
	}
	return 2
}

// Spacing implements list.ItemDelegate.
func (d Delegate) Spacing() int { return 1 }

// Update implements list.ItemDelegate.
func (d Delegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

// Render implements list.ItemDelegate.
func (d Delegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	it, ok := item.(list.DefaultItem)
	if !ok {
		return
	}

	filtering := m.FilterState() == list.Filtering

	title, desc := d.styles.NormalTitle, d.styles.NormalDesc
	switch {
	case filtering && m.FilterValue() == "":
		title, desc = d.styles.DimmedTitle, d.styles.DimmedDesc
	case index == m.Index() && !filtering:
		title, desc = d.styles.SelectedTitle, d.styles.SelectedDesc
	}

	var matches []int
	if m.FilterState() != list.Unfiltered {
		matches = m.MatchesForItem(index)
	}

	plain := title.Inline(true) // colors only, no border or padding
	matched := d.styles.FilterMatch.Inherit(plain).Inline(true)
	width := max(m.Width()-title.GetHorizontalFrameSize(), 1)

	r := []rune(it.Title())
	end, start, cut := wrap(r, width)

	second := highlight(r[start:], start, matches, matched, plain)
	if cut {
		second = plain.Render("…") + second
	}
	out := title.Render(highlight(r[:end], 0, matches, matched, plain) + "\n" + second)

	if d.showDesc {
		out += "\n" + desc.Render(runewidth.Truncate(it.Description(), width, "…"))
	}
	_, _ = fmt.Fprint(w, out)
}

// wrap splits r into r[:end] and r[start:], each at most width cells wide.
// cut reports that the middle was dropped; one cell is then left for "…".
func wrap(r []rune, width int) (end, start int, cut bool) {
	used := 0
	for end < len(r) && used+runewidth.RuneWidth(r[end]) <= width {
		used += runewidth.RuneWidth(r[end])
		end++
	}
	if runewidth.StringWidth(string(r[end:])) <= width {
		return end, end, false
	}

	start, used = len(r), 0
	for start > end && used+runewidth.RuneWidth(r[start-1]) <= width-1 {
		start--
		used += runewidth.RuneWidth(r[start])
	}
	return end, start, true
}

// highlight styles the filter matches in a fragment starting at offset.
func highlight(part []rune, offset int, matches []int, matched, plain lipgloss.Style) string {
	var local []int
	for _, i := range matches {
		if i >= offset && i < offset+len(part) {
			local = append(local, i-offset)
		}
	}
	return lipgloss.StyleRunes(string(part), local, matched, plain)
}
