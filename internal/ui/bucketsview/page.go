package bucketsview

import (
	"context"
	"errors"
	"fmt"

	bkey "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/format"
	"lazynats/internal/ui/modal"
	"lazynats/internal/ui/statusbar"
	"lazynats/internal/ui/tab"
	"lazynats/internal/ui/theme"
)

const pageTitle = "Buckets"

// Page adapts Model to tab.Page.
type Page struct{ Model }

var _ tab.Page = Page{}

// NewPage creates the Buckets tab for the given connection generation.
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

func (p Page) openCreate() tea.Cmd {
	switch p.focus {
	case FocusBuckets:
		return modal.Open(p.createBucketDialog())
	case FocusKeys:
		if d := p.createBucketKeyDialog(); d != nil {
			return modal.Open(d)
		}
	}
	return nil
}

func (p Page) openDelete() tea.Cmd {
	switch p.focus {
	case FocusBuckets:
		if d, ok := p.deleteBucketDialog(); ok {
			return modal.Open(d)
		}
	case FocusKeys:
		if d, ok := p.deleteBucketKeyDialog(); ok {
			return modal.Open(d)
		}
	}
	return nil
}

// Resize fits the tab into the given area.
func (p Page) Resize(width, height int) tab.Page {
	p.SetSize(width, height)
	return p
}

// Refresh resets filters and reloads the buckets.
func (p Page) Refresh() (tab.Page, tea.Cmd) {
	p.ResetFilter()
	return p, p.Init()
}

// Hints returns status bar hints for the current mode and focus.
func (p Page) Hints() []statusbar.Hint {
	if p.InContentMode() {
		return statusbar.ContentHints()
	}
	if p.focus == FocusBuckets {
		return statusbar.ListHints(statusbar.Hint{Key: "w", Action: "watch"})
	}
	return statusbar.SubjectHints()
}

// StopWatch watcher
func (p Page) StopWatch() { p.Model.StopWatch() }

// createBucketDialog returns the "new bucket" form.
// Additional fields can be added to form
func (p Page) createBucketDialog() modal.Dialog {
	client, gen := p.client, p.gen
	form := modal.NewForm(p.theme, "New bucket (KV)", "enter — create · esc — cancel",
		[]modal.FieldSpec{{Label: "Name", Placeholder: "config"}})
	return modal.FormDialog(form, func(values []string) (tea.Cmd, error) {
		name := values[0]
		if name == "" {
			return nil, errors.New("Bucket name cannot be empty")
		}
		return tab.Action(pageTitle, gen, fmt.Sprintf("Bucket %q was created", name),
			func(ctx context.Context) error { return client.CreateBucket(ctx, name) }), nil
	})
}

// createBucketKeyDialog returns the "new keyValue" form.
// Additional fields can be added to form
func (p Page) createBucketKeyDialog() modal.Dialog {
	client, gen := p.client, p.gen
	kvName, ok := p.SelectedBucketName()
	if !ok {
		return nil
	}

	form := modal.NewForm(p.theme, "New keyValue", "tab — switch · ctrl+s — create · esc — cancel",
		[]modal.FieldSpec{
			{Label: "Key", Placeholder: "key"},
			{Label: "Value", Placeholder: "key: value\nkey1: value1", Multiline: true},
		})
	return modal.FormDialog(form, func(values []string) (tea.Cmd, error) {
		key, value, err := parseKeyValue(values)
		if err != nil {
			return nil, err
		}
		return tab.Action(pageTitle, gen, fmt.Sprintf("Key %q was created", key),
			func(ctx context.Context) error { return client.CreateKeyValue(ctx, kvName, key, value) }), nil
	})
}

// DeleteDialog asks to destroy the selected bucket.
func (p Page) deleteBucketDialog() (modal.Dialog, bool) {
	name, ok := p.SelectedBucketName()
	if !ok {
		return nil, false
	}
	client := p.client
	confirm := modal.NewConfirm(p.theme, "Delete bucket",
		fmt.Sprintf("Bucket %q will be destroyed along with all keys. This action is irreversible.", name), true)
	return modal.ConfirmDialog(confirm, tab.Action(pageTitle, p.gen, fmt.Sprintf("Bucket %q deleted", name),
		func(ctx context.Context) error { return client.DeleteBucket(ctx, name) })), true
}

// DeleteDialog asks to destroy the selected bucket.
func (p Page) deleteBucketKeyDialog() (modal.Dialog, bool) {
	name, ok := p.SelectedBucketName()
	if !ok {
		return nil, false
	}
	key, ok := p.SelectedBucketKey()
	if !ok {
		return nil, false
	}
	client := p.client
	confirm := modal.NewConfirm(p.theme, "Delete key",
		fmt.Sprintf("Key %q in bucket %q will be destroyed. This action is irreversible.", key, name), true)
	return modal.ConfirmDialog(confirm, tab.Action(pageTitle, p.gen, fmt.Sprintf("Key %q deleted", key),
		func(ctx context.Context) error { return client.DeleteKey(ctx, name, key) })), true
}

func parseKeyValue(values []string) (key, value string, err error) {
	key = values[0]
	if key == "" {
		return "", "", errors.New("key cannot be empty")
	}
	value, err = format.YAMLToJSON(values[1])
	if err != nil {
		return "", "", err
	}
	return key, value, nil
}
