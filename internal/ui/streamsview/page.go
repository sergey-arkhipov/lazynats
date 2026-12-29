package streamsview

import (
	"context"
	"errors"
	"fmt"
	"strings"

	bkey "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/modal"
	"lazynats/internal/ui/statusbar"
	"lazynats/internal/ui/tab"
	"lazynats/internal/ui/theme"
)

const pageTitle = "Streams"

// Page adapts Model to tab.Page.
type Page struct{ Model }

var _ tab.Page = Page{}

// NewPage creates the Streams tab for the given connection generation.
func NewPage(client *natsclient.Client, th theme.Theme, gen int) Page {
	m := New(client, th)
	m.SetGeneration(gen)
	return Page{m}
}

// Title returns the tab name.
func (p Page) Title() string { return pageTitle }

// Update handles messages and reloads the list after own actions.
func (p Page) Update(msg tea.Msg) (tab.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tab.ActionDoneMsg:
		if msg.Owner == pageTitle && msg.Gen == p.gen && msg.Err == nil {
			return p, p.Init()
		}
		return p, nil
	case tea.KeyMsg:
		// While filtering, the key is text for the filter.
		if bkey.Matches(msg, tab.NewKey) && !p.Filtering() {
			return p, p.openCreate()
		}
		if bkey.Matches(msg, tab.DeleteKey) && !p.Filtering() {
			return p, p.openDelete()
		}
	}
	var cmd tea.Cmd
	p.Model, cmd = p.Model.Update(msg)
	return p, cmd
}

// TODO: Создание сообщений в стрим
func (p Page) openCreate() tea.Cmd {
	if p.focus == FocusStreams {
		return modal.Open(p.createStreamDialog()) // former CreateDialog
	}
	// subject, ok := p.SelectedSubject()
	// if !ok {
	// 	return nil
	// }
	// return modal.Open(p.publishDialog(subject))
	return nil
}

// TODO: Удаление сообщений
func (p Page) openDelete() tea.Cmd {
	if p.focus == FocusStreams {
		if d, ok := p.deleteStreamDialog(); ok {
			return modal.Open(d) // former CreateDialog
		}
	}
	// subject, ok := p.SelectedSubject()
	// if !ok {
	// 	return nil
	// }
	// return modal.Open(p.deleteMsg(subject))
	return nil
}

// Resize fits the tab into the given area.
func (p Page) Resize(width, height int) tab.Page {
	p.SetSize(width, height)
	return p
}

// Refresh resets filters and reloads the streams.
func (p Page) Refresh() (tab.Page, tea.Cmd) {
	p.ResetFilter()
	return p, p.Init()
}

// Hints returns status bar hints for the current mode and focus.
func (p Page) Hints() []statusbar.Hint {
	switch {
	case p.InContentMode():
		return statusbar.ContentHints()
	case p.focus == FocusStreams:
		return statusbar.ListHints()
	default:
		return statusbar.SubjectHints()
	}
}

// createStreamDialog returns the "new stream" form.
// Additional field can be added to form
func (p Page) createStreamDialog() modal.Dialog {
	client, gen := p.client, p.gen
	form := modal.NewForm(p.theme, "New stream",
		"tab — next field · enter — create · esc — cancel",
		[]modal.FieldSpec{
			{Label: "Name", Placeholder: "orders"},
			{Label: "Subjects (comma separated)", Placeholder: "orders.*, orders.created"},
		})
	return modal.FormDialog(form, func(values []string) (tea.Cmd, error) {
		name := values[0]
		if name == "" {
			return nil, errors.New("stream name cannot be empty")
		}
		subjects := splitSubjects(values[1])
		if len(subjects) == 0 {
			return nil, errors.New("at least one subject is required")
		}
		return tab.Action(pageTitle, gen, fmt.Sprintf("Stream %q created", name),
			func(ctx context.Context) error { return client.CreateStream(ctx, name, subjects) }), nil
	})
}

// deleteStreamDialog asks to delete the selected stream.
func (p Page) deleteStreamDialog() (modal.Dialog, bool) {
	name, ok := p.SelectedStreamName()
	if !ok {
		return nil, false
	}
	client := p.client
	confirm := modal.NewConfirm(p.theme, "Delete stream",
		fmt.Sprintf("Stream %q will be deleted along with all messages. This action is irreversible.", name), true)
	return modal.ConfirmDialog(confirm, tab.Action(pageTitle, p.gen, fmt.Sprintf("Stream %q deleted", name),
		func(ctx context.Context) error { return client.DeleteStream(ctx, name) })), true
}

func splitSubjects(s string) []string {
	var subjects []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			subjects = append(subjects, part)
		}
	}
	return subjects
}
