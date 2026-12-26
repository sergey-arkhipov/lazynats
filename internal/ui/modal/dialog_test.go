package modal

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/ui/theme"
)

type doneMsg struct{}

func done() tea.Msg { return doneMsg{} }

func testFormDialog(submit SubmitFunc) Dialog {
	form := NewForm(theme.Default(), "Form title", "hint", []FieldSpec{{Label: "Name"}})
	return FormDialog(form, submit).Resize(100, 30)
}

func TestFormDialogSubmitError(t *testing.T) {
	d := testFormDialog(func([]string) (tea.Cmd, error) { return done, errors.New("bad name") })

	d, cmd := d.Update(FormSubmittedMsg{Values: []string{""}})

	assert.Nil(t, cmd, "the command must not run after an error")
	require.NotNil(t, d, "form must stay open")
	assert.Contains(t, stripANSI(d.View()), "bad name")
}

func TestFormDialogSubmit(t *testing.T) {
	var got []string
	d := testFormDialog(func(values []string) (tea.Cmd, error) {
		got = values
		return done, nil
	})

	d, cmd := d.Update(FormSubmittedMsg{Values: []string{"orders"}})

	assert.Nil(t, d)
	require.NotNil(t, cmd)
	assert.Equal(t, doneMsg{}, cmd())
	assert.Equal(t, []string{"orders"}, got)
}

func TestFormDialogInputAndCancel(t *testing.T) {
	d := testFormDialog(nil)

	d, _ = d.Update(runeKey('z'))
	require.NotNil(t, d)
	assert.Contains(t, stripANSI(d.View()), "z")

	d, cmd := d.Update(FormCancelledMsg{})
	assert.Nil(t, d)
	assert.Nil(t, cmd)
}

func TestConfirmDialog(t *testing.T) {
	d := ConfirmDialog(NewConfirm(theme.Default(), "Delete", "sure?", true), done).Resize(100, 30)
	assert.Contains(t, stripANSI(d.View()), "sure?")

	// A key is turned into an answer message first.
	next, cmd := d.Update(runeKey('y'))
	require.NotNil(t, next)
	assert.Equal(t, ConfirmResultMsg{Confirmed: true}, cmd())

	next, cmd = d.Update(ConfirmResultMsg{Confirmed: true})
	assert.Nil(t, next)
	require.NotNil(t, cmd)
	assert.Equal(t, doneMsg{}, cmd())

	next, cmd = d.Update(ConfirmResultMsg{Confirmed: false})
	assert.Nil(t, next)
	assert.Nil(t, cmd, "cancel must not run the action")
}

func TestPickerDialog(t *testing.T) {
	selected := -1
	d := PickerDialog(testPicker(3, 0),
		func(i int) tea.Cmd { selected = i; return done },
		func() Dialog { return testFormDialog(nil) },
	).Resize(100, 30)
	assert.Contains(t, stripANSI(d.View()), "Connections")

	next, _ := d.Update(runeKey('j'))
	require.NotNil(t, next)

	next, cmd := d.Update(PickerSelectedMsg{Index: 2})
	assert.Nil(t, next)
	assert.NotNil(t, cmd)
	assert.Equal(t, 2, selected)

	next, cmd = d.Update(PickerNewMsg{})
	assert.Nil(t, cmd)
	require.NotNil(t, next)
	assert.Contains(t, stripANSI(next.View()), "Form title")

	next, cmd = d.Update(PickerCancelledMsg{})
	assert.Nil(t, next)
	assert.Nil(t, cmd)
}
