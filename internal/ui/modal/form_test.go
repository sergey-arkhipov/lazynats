package modal

import (
	"os"
	"regexp"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/ui/theme"
)

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripANSI(s string) string {
	return ansiRE.ReplaceAllString(s, "")
}

// TestMain forces a color profile so lipgloss actually emits ANSI codes
// under `go test` (no TTY) instead of silently rendering plain text.
func TestMain(m *testing.M) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	os.Exit(m.Run())
}

func runeKey(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func key(t tea.KeyType) tea.KeyMsg {
	return tea.KeyMsg{Type: t}
}

func newTestForm(specs ...FieldSpec) FormModel {
	return NewForm(theme.Theme{}, "t", "h", specs)
}

var (
	single = FieldSpec{Label: "Name"}
	multi  = FieldSpec{Label: "Body", Multiline: true}
)

// isSubmit runs cmd (if any) and reports whether it produced FormSubmittedMsg.
func isSubmit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(FormSubmittedMsg)
	return ok
}

// requireSubmitted asserts that cmd submits the form and returns the values.
func requireSubmitted(t *testing.T, cmd tea.Cmd) []string {
	t.Helper()
	require.NotNil(t, cmd)
	msg, ok := cmd().(FormSubmittedMsg)
	require.True(t, ok, "expected FormSubmittedMsg")
	return msg.Values
}

// assertOnlyFocused checks that exactly the field at idx has focus.
func assertOnlyFocused(t *testing.T, m FormModel, idx int) {
	t.Helper()
	assert.Equal(t, idx, m.focus)
	for i, f := range m.fields {
		focused := f.input.Focused()
		if f.multiline {
			focused = f.area.Focused()
		}
		assert.Equal(t, i == idx, focused, "fields[%d] focused", i)
	}
}

// ---------------------------------------------------------------------
// NewForm
// ---------------------------------------------------------------------

func TestNewForm_BuildsFieldsFromSpecs(t *testing.T) {
	specs := []FieldSpec{
		{Label: "Name", Placeholder: "orders"},
		{Label: "Subjects (comma's split)", Placeholder: "orders.*, orders.created"},
	}
	m := NewForm(theme.Theme{}, "New stream", "tab — next field", specs)

	assert.Equal(t, "New stream", m.title)
	assert.Equal(t, "tab — next field", m.hint)
	require.Len(t, m.fields, 2)
	for i, spec := range specs {
		f := m.fields[i]
		assert.False(t, f.multiline)
		assert.Equal(t, spec.Label, f.label)
		assert.Equal(t, spec.Placeholder, f.input.Placeholder)
		assert.Equal(t, 512, f.input.CharLimit)
		assert.Equal(t, 46, f.input.Width)
	}
}

func TestNewForm_BuildsMultilineField(t *testing.T) {
	m := newTestForm(FieldSpec{Label: "Body", Placeholder: "payload", Multiline: true})

	require.Len(t, m.fields, 1)
	f := m.fields[0]
	assert.True(t, f.multiline)
	assert.Equal(t, "Body", f.label)
	assert.Equal(t, "payload", f.area.Placeholder)
	assert.Equal(t, 4096, f.area.CharLimit)
	assert.False(t, f.area.ShowLineNumbers)
	assert.Equal(t, 6, f.area.Height())
	// SetWidth(46) includes the prompt, so the text area itself is narrower.
	assert.LessOrEqual(t, f.area.Width(), 46)
}

func TestNewForm_OnlyFirstFieldStartsFocused(t *testing.T) {
	cases := map[string][]FieldSpec{
		"single first":    {single, multi, single},
		"multiline first": {multi, single, multi},
	}
	for name, specs := range cases {
		t.Run(name, func(t *testing.T) {
			assertOnlyFocused(t, newTestForm(specs...), 0)
		})
	}
}

func TestNewForm_EmptySpecsProducesNoFields(t *testing.T) {
	assert.Empty(t, newTestForm().fields)
}

// ---------------------------------------------------------------------
// SetSize / SetError / Values
// ---------------------------------------------------------------------

func TestSetSize(t *testing.T) {
	m := newTestForm(single)
	m.SetSize(100, 40)
	assert.Equal(t, 100, m.width)
	assert.Equal(t, 40, m.height)
}

func TestSetError(t *testing.T) {
	m := newTestForm(single)
	require.Empty(t, m.errMsg)
	m.SetError("Name cannot be empty")
	assert.Equal(t, "Name cannot be empty", m.errMsg)
}

func TestValues_TrimsWhitespaceAndPreservesOrder(t *testing.T) {
	m := newTestForm(single, single)
	m.fields[0].input.SetValue("  orders  ")
	m.fields[1].input.SetValue("orders.*, orders.created")

	assert.Equal(t, []string{"orders", "orders.*, orders.created"}, m.Values())
}

func TestValues_MultilineTrimsOuterAndKeepsInnerNewlines(t *testing.T) {
	m := newTestForm(single, multi)
	m.fields[0].input.SetValue("orders")
	m.fields[1].area.SetValue("\n  {\n  \"id\": 1\n}  \n")

	assert.Equal(t, []string{"orders", "{\n  \"id\": 1\n}"}, m.Values())
}

func TestValues_EmptyFieldsGiveEmptyStrings(t *testing.T) {
	assert.Equal(t, []string{"", ""}, newTestForm(single, multi).Values())
}

// ---------------------------------------------------------------------
// Update: esc / ctrl+s
// ---------------------------------------------------------------------

func TestUpdate_EscReturnsFormCancelledMsg(t *testing.T) {
	for name, spec := range map[string]FieldSpec{"single": single, "multiline": multi} {
		t.Run(name, func(t *testing.T) {
			_, cmd := newTestForm(spec).Update(key(tea.KeyEsc))
			require.NotNil(t, cmd)
			assert.IsType(t, FormCancelledMsg{}, cmd())
		})
	}
}

func TestUpdate_CtrlSSubmitsFromAnyField(t *testing.T) {
	m := newTestForm(multi, single)
	m.fields[0].area.SetValue("line1\nline2")
	m.fields[1].input.SetValue("orders")
	want := []string{"line1\nline2", "orders"}

	_, cmd := m.Update(key(tea.KeyCtrlS))
	assert.Equal(t, want, requireSubmitted(t, cmd), "from multiline field")

	m, _ = m.Update(key(tea.KeyTab))
	_, cmd = m.Update(key(tea.KeyCtrlS))
	assert.Equal(t, want, requireSubmitted(t, cmd), "from single-line field")
}

// ---------------------------------------------------------------------
// Update: focus cycling
// ---------------------------------------------------------------------

func TestUpdate_TabAdvancesFocusAndWraps(t *testing.T) {
	m := newTestForm(single, multi, single)
	for _, want := range []int{1, 2, 0} {
		m, _ = m.Update(key(tea.KeyTab))
		assertOnlyFocused(t, m, want)
	}
}

func TestUpdate_ShiftTabMovesFocusBackwardAndWraps(t *testing.T) {
	m := newTestForm(single, multi, single)
	for _, want := range []int{2, 1, 0} {
		m, _ = m.Update(key(tea.KeyShiftTab))
		assertOnlyFocused(t, m, want)
	}
}

func TestUpdate_DownActsLikeTab(t *testing.T) {
	m, _ := newTestForm(single, single).Update(key(tea.KeyDown))
	assertOnlyFocused(t, m, 1)
}

func TestUpdate_UpActsLikeShiftTab(t *testing.T) {
	m, _ := newTestForm(single, single).Update(key(tea.KeyUp))
	assertOnlyFocused(t, m, 1)
}

func TestUpdate_UpDownInMultilineMoveCursorNotFocus(t *testing.T) {
	m := newTestForm(multi, single)
	m.fields[0].area.SetValue("one\ntwo\nthree")
	require.Equal(t, 2, m.fields[0].area.Line())

	m, _ = m.Update(key(tea.KeyUp))
	assert.Equal(t, 1, m.fields[0].area.Line())
	assertOnlyFocused(t, m, 0)

	m, _ = m.Update(key(tea.KeyDown))
	assert.Equal(t, 2, m.fields[0].area.Line())
	assertOnlyFocused(t, m, 0)
}

// ---------------------------------------------------------------------
// Update: enter
// ---------------------------------------------------------------------

func TestUpdate_EnterOnNonLastField_AdvancesFocusWithoutSubmitting(t *testing.T) {
	m, cmd := newTestForm(single, single).Update(key(tea.KeyEnter))
	assertOnlyFocused(t, m, 1)
	assert.False(t, isSubmit(cmd))
}

func TestUpdate_EnterOnLastField_SubmitsWithCurrentValues(t *testing.T) {
	m := newTestForm(single)
	m.fields[0].input.SetValue("  config  ")

	_, cmd := m.Update(key(tea.KeyEnter))
	assert.Equal(t, []string{"config"}, requireSubmitted(t, cmd))
}

func TestUpdate_EnterAdvancesThroughAllFieldsThenSubmits(t *testing.T) {
	m := newTestForm(single, single)
	m.fields[0].input.SetValue("orders")
	m.fields[1].input.SetValue("orders.*")

	m, cmd := m.Update(key(tea.KeyEnter))
	require.False(t, isSubmit(cmd))

	_, cmd = m.Update(key(tea.KeyEnter))
	assert.Equal(t, []string{"orders", "orders.*"}, requireSubmitted(t, cmd))
}

func TestUpdate_EnterInMultilineInsertsNewline(t *testing.T) {
	// Both positions matter: on the last field enter must not submit,
	// on a non-last field it must not move focus.
	cases := map[string][]FieldSpec{
		"last field":     {multi},
		"non-last field": {multi, single},
	}
	for name, specs := range cases {
		t.Run(name, func(t *testing.T) {
			m := newTestForm(specs...)
			m, _ = m.Update(runeKey('a'))
			m, cmd := m.Update(key(tea.KeyEnter))
			assert.False(t, isSubmit(cmd))
			m, _ = m.Update(runeKey('b'))

			assert.Equal(t, "a\nb", m.fields[0].area.Value())
			assertOnlyFocused(t, m, 0)
		})
	}
}

// ---------------------------------------------------------------------
// Update: character input goes to the focused field only
// ---------------------------------------------------------------------

func TestUpdate_CharacterInputUpdatesOnlyFocusedField(t *testing.T) {
	m := newTestForm(single, multi)

	m, _ = m.Update(runeKey('x'))
	assert.Equal(t, []string{"x", ""}, m.Values())

	m, _ = m.Update(key(tea.KeyTab))
	m, _ = m.Update(runeKey('y'))
	assert.Equal(t, []string{"x", "y"}, m.Values())
}

// ---------------------------------------------------------------------
// View
// ---------------------------------------------------------------------

func TestView_ContainsTitleLabelsAndHint(t *testing.T) {
	m := NewForm(theme.Theme{}, "New bucket (KV)", "enter — create · esc — cancel", []FieldSpec{
		{Label: "Name", Placeholder: "config"},
	})
	m.SetSize(80, 24)

	out := stripANSI(m.View())
	assert.Contains(t, out, "New bucket (KV)")
	assert.Contains(t, out, "Name:")
	assert.Contains(t, out, "enter — create · esc — cancel")
}

func TestView_RendersMultilineField(t *testing.T) {
	m := newTestForm(multi)
	m.SetSize(80, 24)
	m.fields[0].area.SetValue("first line\nsecond line")

	out := stripANSI(m.View())
	assert.Contains(t, out, "Body:")
	assert.Contains(t, out, "first line")
	assert.Contains(t, out, "second line")
}

func TestView_ShowsErrorMessageWhenSet(t *testing.T) {
	m := newTestForm(single)
	m.SetSize(80, 24)
	m.SetError("Name cannot be empty")

	assert.Contains(t, stripANSI(m.View()), "Name cannot be empty")
}

func TestView_NoErrorMessageWhenNotSet(t *testing.T) {
	m := newTestForm(single)
	m.SetSize(80, 24)

	assert.NotContains(t, stripANSI(m.View()), "cannot be empty")
}

func TestView_DoesNotPanicWithoutSetSize(t *testing.T) {
	m := newTestForm(single, multi)
	assert.NotPanics(t, func() { _ = m.View() })
}
