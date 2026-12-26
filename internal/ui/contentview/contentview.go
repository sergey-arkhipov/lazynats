// Package contentview — the content viewing panel (subject's messages
// or a key's value). Replaces the right-hand list panel on Enter,
// Esc returns back to the list. Text is plain and mouse-selectable
// in the terminal as-is; additionally, "y" copies the whole content
// to the system clipboard.
package contentview

import (
	"strings"

	"lazynats/internal/ui/format"
	"lazynats/internal/ui/theme"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// CopyResultMsg — the result of an attempt to copy content to the
// clipboard, used to show a status to the user (e.g. in a status line).
type CopyResultMsg struct {
	Err error
}

// Model — state of the viewing panel.
type Model struct {
	theme theme.Theme

	title    string // subject / key — context of what is being viewed
	subtitle string // extra info: seq/time/revision, etc.
	body     string // raw text for display and copying
	notice   string // short status of the last action (e.g. copying)

	vp     viewport.Model
	width  int
	height int
}

// New creates an empty viewing panel.
func New(th theme.Theme) Model {
	return Model{
		theme: th,
		vp:    viewport.New(0, 0),
	}
}

// recalcViewportHeight recomputes how much vertical space the header
// block takes (which depends on title/subtitle and can wrap at narrow
// widths) and resizes the viewport to fill what's left. Must run after
// any change to title, subtitle, notice, or the panel's width/height —
// otherwise a header that grows (e.g. a longer subtitle after messages
// load) leaves the viewport sized for the old, shorter header, and the
// total rendered height overflows the terminal.
func (m *Model) recalcViewportHeight() {
	headerHeight := lipgloss.Height(m.headerBlock()) + 1
	vpHeight := m.height - headerHeight
	vpHeight = max(vpHeight, 0)
	m.vp.Width = m.width
	m.vp.Height = vpHeight
}

// SetContent [TODO:description]
func (m *Model) SetContent(title, subtitle, body string) {
	m.title = title
	m.subtitle = subtitle
	m.body = body
	m.notice = ""
	m.recalcViewportHeight()
	m.setWrappedContent()
	m.vp.GotoTop()
}

// SetSize [TODO:description]
func (m *Model) SetSize(width, height int) {
	m.width, m.height = width, height
	m.recalcViewportHeight()
	if m.body != "" {
		m.setWrappedContent()
	}
}

func (m *Model) setWrappedContent() {
	content := format.HighlightMixedContent(
		format.StripEmojiSelector(m.body),
		m.theme.JSONPalette(),
	)
	if m.width > 0 {
		m.vp.SetContent(format.HardWrap(content, m.width))
	} else {
		m.vp.SetContent(content)
	}
}

// Body returns the raw content — what goes to the clipboard on "y".
func (m Model) Body() string { return m.body }

// Update handles scrolling and copying. Esc is handled by the
// parent model (streamsview/bucketsview) — it decides when to
// leave viewing mode and go back to the list.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "y" {
			body := ansi.Strip(m.body)
			return m, func() tea.Msg {
				return CopyResultMsg{Err: clipboard.WriteAll(body)}
			}
		}
	case CopyResultMsg:
		if msg.Err != nil {
			m.notice = "copy failed: " + msg.Err.Error()
		} else {
			m.notice = "copied to clipboard"
		}
		m.recalcViewportHeight()
		return m, nil
	}

	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

// headerBlock renders the title/subtitle/notice block, wrapped to
// m.width the same way the body content is wrapped, so it never
// exceeds the available terminal width.
func (m Model) headerBlock() string {
	th := m.theme

	wrapStyle := func(style lipgloss.Style, text string) string {
		if text == "" {
			return ""
		}
		if m.width > 0 {
			text = format.HardWrap(text, m.width)
		}
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			lines[i] = style.Render(line)
		}
		return strings.Join(lines, "\n")
	}

	titleLine := wrapStyle(th.Title, format.StripEmojiSelector(m.title))

	var metaLine string
	if m.subtitle != "" {
		metaLine = wrapStyle(th.Muted, m.subtitle)
	}
	if m.notice != "" {
		if metaLine != "" {
			metaLine += "  "
		}
		metaLine += wrapStyle(th.Success, m.notice)
	}

	if metaLine == "" {
		return titleLine
	}
	return lipgloss.JoinVertical(lipgloss.Left, titleLine, metaLine)
}

// View renders the header and the scrollable content.
func (m Model) View() string {
	return lipgloss.JoinVertical(lipgloss.Left,
		m.headerBlock(),
		m.theme.Muted.Render(format.DividerLine(m.width)),
		m.vp.View(),
	)
}

// SetBytes [TODO:description]
func (m *Model) SetBytes(title, subtitle string, data []byte) {
	m.SetContent(title, subtitle, string(format.PrettifyJSON(data)))
}
