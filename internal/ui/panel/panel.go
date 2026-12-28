// Package panel implements the two-panel layout shared by the tabs:
// a list on the left and details on the right, stacked on narrow screens.
package panel

import "github.com/charmbracelet/lipgloss"

// Mode is what the right panel shows.
type Mode int

// Right panel modes.
const (
	ModeList    Mode = iota // list of keys or subjects
	ModeContent             // value or message viewer
)

const (
	minListWidth = 20
	maxListWidth = 50
	listRatio    = 4 // left = total width / listRatio
)

// Layout holds the inner (frameless) sizes of both panels.
type Layout struct {
	Vertical       bool
	LeftW, LeftH   int
	RightW, RightH int
}

// Split divides width×height between two panels framed with frame.
func Split(frame lipgloss.Style, width, height int) Layout {
	frameW := frame.GetHorizontalFrameSize()
	frameH := frame.GetVerticalFrameSize()

	if width < minListWidth*2+frameW*2 {
		w := max(width-frameW, 0)
		h := max(height/2-frameH, 0)
		return Layout{Vertical: true, LeftW: w, LeftH: h, RightW: w, RightH: h}
	}

	left := min(max(width/listRatio, minListWidth+frameW), maxListWidth+frameW)
	h := max(height-frameH, 0)

	return Layout{
		LeftW:  left - frameW,
		LeftH:  h,
		RightW: max(width-left-frameW, 0),
		RightH: h,
	}
}

// Render frames both views, forcing each to its exact size.
func (l Layout) Render(leftStyle, rightStyle lipgloss.Style, left, right string) string {
	left = leftStyle.Render(fit(left, l.LeftW, l.LeftH))
	right = rightStyle.Render(fit(right, l.RightW, l.RightH))

	if l.Vertical {
		return lipgloss.JoinVertical(lipgloss.Left, left, right)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

// fit truncates and then pads view to w×h. Truncation goes first:
// Style.Width would wrap long lines and add extra rows.
func fit(view string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	cut := lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(view)
	return lipgloss.Place(w, h, lipgloss.Left, lipgloss.Top, cut)
}
