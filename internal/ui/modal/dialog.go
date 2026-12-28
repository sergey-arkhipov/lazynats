package modal

import tea "github.com/charmbracelet/bubbletea"

// Dialog is an open modal window that owns its state and the reaction to the
// user's answer. Update returns nil when the dialog is closed.
type Dialog interface {
	Update(tea.Msg) (Dialog, tea.Cmd)
	Resize(width, height int) Dialog
	View() string
}

// OpenMsg asks the root model to show a dialog.
type OpenMsg struct{ Dialog Dialog }

// Open returns a command that opens d.
func Open(d Dialog) tea.Cmd {
	return func() tea.Msg { return OpenMsg{Dialog: d} }
}

// SubmitFunc handles form values. An error keeps the form open and is shown in it.
type SubmitFunc func(values []string) (tea.Cmd, error)

type formDialog struct {
	form   FormModel
	submit SubmitFunc
}

// FormDialog turns a form into a Dialog.
func FormDialog(form FormModel, submit SubmitFunc) Dialog {
	return formDialog{form: form, submit: submit}
}

func (d formDialog) Update(msg tea.Msg) (Dialog, tea.Cmd) {
	switch msg := msg.(type) {
	case FormSubmittedMsg:
		cmd, err := d.submit(msg.Values)
		if err != nil {
			d.form.SetError(err.Error())
			return d, nil
		}
		return nil, cmd
	case FormCancelledMsg:
		return nil, nil
	}
	var cmd tea.Cmd
	d.form, cmd = d.form.Update(msg)
	return d, cmd
}

func (d formDialog) Resize(width, height int) Dialog {
	d.form.SetSize(width, height)
	return d
}

func (d formDialog) View() string { return d.form.View() }

type confirmDialog struct {
	confirm ConfirmModel
	action  tea.Cmd
}

// ConfirmDialog runs action if the user confirms.
func ConfirmDialog(confirm ConfirmModel, action tea.Cmd) Dialog {
	return confirmDialog{confirm: confirm, action: action}
}

func (d confirmDialog) Update(msg tea.Msg) (Dialog, tea.Cmd) {
	if result, ok := msg.(ConfirmResultMsg); ok {
		if result.Confirmed {
			return nil, d.action
		}
		return nil, nil
	}
	var cmd tea.Cmd
	d.confirm, cmd = d.confirm.Update(msg)
	return d, cmd
}

func (d confirmDialog) Resize(width, height int) Dialog {
	d.confirm.SetSize(width, height)
	return d
}

func (d confirmDialog) View() string { return d.confirm.View() }

type pickerDialog struct {
	picker        PickerModel
	width, height int
	onSelect      func(index int) tea.Cmd
	onNew         func() Dialog
}

// PickerDialog calls onSelect for a chosen item; onNew returns the dialog
// that replaces the picker when the user wants to enter a new item.
func PickerDialog(picker PickerModel, onSelect func(int) tea.Cmd, onNew func() Dialog) Dialog {
	return pickerDialog{picker: picker, onSelect: onSelect, onNew: onNew}
}

func (d pickerDialog) Update(msg tea.Msg) (Dialog, tea.Cmd) {
	switch msg := msg.(type) {
	case PickerSelectedMsg:
		return nil, d.onSelect(msg.Index)
	case PickerNewMsg:
		return d.onNew().Resize(d.width, d.height), nil
	case PickerCancelledMsg:
		return nil, nil
	}
	var cmd tea.Cmd
	d.picker, cmd = d.picker.Update(msg)
	return d, cmd
}

func (d pickerDialog) Resize(width, height int) Dialog {
	d.width, d.height = width, height
	d.picker.SetSize(width, height)
	return d
}

func (d pickerDialog) View() string { return d.picker.View() }
