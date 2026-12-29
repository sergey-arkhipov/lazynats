package modal

import (
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"lazynats/internal/ui/theme"
)

// FormSubmittedMsg is sent when the user has confirmed the form
// (Ctrl+S, or Enter in the last single-line field).
type FormSubmittedMsg struct {
	Values []string
}

// FormCancelledMsg -send by Esc.
type FormCancelledMsg struct{}

// FieldSpec one form field.
type FieldSpec struct {
	Label       string
	Placeholder string
	Multiline   bool
}

type formField struct {
	label     string
	multiline bool
	input     textinput.Model // если !multiline
	area      textarea.Model  // если multiline
}

func newField(spec FieldSpec) formField {
	f := formField{label: spec.Label, multiline: spec.Multiline}
	if spec.Multiline {
		ta := textarea.New()
		ta.Placeholder = spec.Placeholder
		ta.CharLimit = 4096
		ta.ShowLineNumbers = false
		ta.SetWidth(46)
		ta.SetHeight(6)
		f.area = ta
		return f
	}
	ti := textinput.New()
	ti.Placeholder = spec.Placeholder
	ti.CharLimit = 512
	ti.Width = 46
	f.input = ti
	return f
}

func (f *formField) value() string {
	if f.multiline {
		return f.area.Value()
	}
	return f.input.Value()
}

func (f *formField) view() string {
	if f.multiline {
		return f.area.View()
	}
	return f.input.View()
}

func (f *formField) focus() {
	if f.multiline {
		f.area.Focus()
		return
	}
	f.input.Focus()
}

func (f *formField) blur() {
	if f.multiline {
		f.area.Blur()
		return
	}
	f.input.Blur()
}

func (f *formField) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if f.multiline {
		f.area, cmd = f.area.Update(msg)
	} else {
		f.input, cmd = f.input.Update(msg)
	}
	return cmd
}

// FormModel — a simple form consisting of several text fields.
// Tab/Shift+Tab switch between fields (↓/↑ too, in single-line fields).
// Ctrl+S submits the form, Esc cancels it. In multiline fields
// Enter inserts a new line.
type FormModel struct {
	theme  theme.Theme
	title  string
	hint   string
	fields []formField
	focus  int
	errMsg string

	width, height int
}

// NewForm creates a form. The first field immediately receives focus.
func NewForm(th theme.Theme, title, hint string, specs []FieldSpec) FormModel {
	fields := make([]formField, len(specs))
	for i, spec := range specs {
		fields[i] = newField(spec)
	}
	if len(fields) > 0 {
		fields[0].focus()
	}
	return FormModel{theme: th, title: title, hint: hint, fields: fields}
}

// SetSize sets the size of the screen on which the form is centered.
func (m *FormModel) SetSize(width, height int) { m.width, m.height = width, height }

// SetError displays an error string below the fields (e.g., after a failed
// validation)—the form remains open.
func (m *FormModel) SetError(msg string) { m.errMsg = msg }

// Values - returns the current field values ​​(trimmed of whitespace),
// in the same order as they were passed to NewForm FieldSpec.
func (m FormModel) Values() []string {
	values := make([]string, len(m.fields))
	for i, f := range m.fields {
		values[i] = strings.TrimSpace(f.value())
	}
	return values
}

// Update handles text input and field switching.
func (m FormModel) Update(msg tea.Msg) (FormModel, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		multiline := m.fields[m.focus].multiline

		switch keyMsg.String() {
		case "esc":
			return m, func() tea.Msg { return FormCancelledMsg{} }

		case "ctrl+s":
			return m, m.submit()

		case "tab":
			m.moveFocus(1)
			return m, nil

		case "shift+tab":
			m.moveFocus(-1)
			return m, nil

		case "down", "up":
			if multiline {
				break // выходим из switch, клавишу получит textarea
			}
			if keyMsg.String() == "down" {
				m.moveFocus(1)
			} else {
				m.moveFocus(-1)
			}
			return m, nil

		case "enter":
			if multiline {
				break // перенос строки
			}
			if m.focus == len(m.fields)-1 {
				return m, m.submit()
			}
			m.moveFocus(1)
			return m, nil
		}
	}

	cmd := m.fields[m.focus].update(msg)
	return m, cmd
}

func (m FormModel) submit() tea.Cmd {
	values := m.Values()
	return func() tea.Msg { return FormSubmittedMsg{Values: values} }
}

func (m *FormModel) moveFocus(delta int) {
	m.fields[m.focus].blur()
	n := len(m.fields)
	m.focus = ((m.focus+delta)%n + n) % n
	m.fields[m.focus].focus()
}

// View renders a centered form over the entire screen.
func (m FormModel) View() string {
	th := m.theme

	rows := []string{th.Title.Render(m.title), ""}
	for _, f := range m.fields {
		rows = append(rows, th.Muted.Render(f.label+":"))
		rows = append(rows, f.view())
	}
	if m.errMsg != "" {
		rows = append(rows, "")
		rows = append(rows, th.Danger.Render(m.errMsg))
	}
	rows = append(rows, "")
	rows = append(rows, th.Muted.Render(m.hint))

	body := lipgloss.JoinVertical(lipgloss.Left, rows...)
	box := th.PanelBorderOn.Width(60).Render(body)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
