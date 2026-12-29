package bucketsview

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/ui/modal"
	"lazynats/internal/ui/statusbar"
	"lazynats/internal/ui/tab"
	"lazynats/internal/ui/theme"
)

// newServerPage returns a page connected to an embedded server that has the
// given buckets, with the list already loaded.
func newServerPage(t *testing.T, buckets ...string) Page {
	t.Helper()
	url := startJetStreamServer(t)
	for _, name := range buckets {
		prepareKVBucket(t, url, name, "test.key", nil)
	}
	client := newTestClient(t, url)
	t.Cleanup(client.Close)

	p := NewPage(client, theme.Default(), 1)
	next, cmd := p.Update(p.Init()())
	if cmd == nil {
		return next.(Page) // бакетов нет, догружать нечего
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c != nil {
				next, _ = next.Update(c())
			}
		}
	} else {
		next, _ = next.Update(msg)
	}
	return next.(Page)
}

// submit sends form values to a dialog, as the form does on the last enter.
func submit(d modal.Dialog, values ...string) (modal.Dialog, tea.Cmd) {
	return d.Update(modal.FormSubmittedMsg{Values: values})
}

// runAction runs a create/delete command and checks who reports the result.
func runAction(t *testing.T, cmd tea.Cmd) tab.ActionDoneMsg {
	t.Helper()
	require.NotNil(t, cmd)
	done, ok := cmd().(tab.ActionDoneMsg)
	require.True(t, ok)
	assert.Equal(t, "Buckets", done.Owner)
	assert.Equal(t, 1, done.Gen)
	return done
}

func TestNewPage(t *testing.T) {
	p := NewPage(nil, theme.Default(), 7)

	assert.Equal(t, "Buckets", p.Title())
	assert.Equal(t, 7, p.gen)
}

func TestPageHints(t *testing.T) {
	p := NewPage(nil, theme.Default(), 0)
	assert.Equal(t, statusbar.ListHints(), p.Hints())

	p.focus = FocusKeys
	assert.Equal(t, statusbar.SubjectHints(), p.Hints())

	p.mode = modeContent
	assert.Equal(t, statusbar.ContentHints(), p.Hints())
}

func TestPageResize(t *testing.T) {
	p := NewPage(nil, theme.Default(), 0).Resize(100, 30).(Page)

	assert.Equal(t, 100, p.width)
	assert.Equal(t, 30, p.height)
}

func TestPageUpdateActionDone(t *testing.T) {
	p := NewPage(nil, theme.Default(), 1)

	tests := []struct {
		name   string
		msg    tab.ActionDoneMsg
		reload bool
	}{
		{"own success", tab.ActionDoneMsg{Owner: "Buckets", Gen: 1}, true},
		{"own error", tab.ActionDoneMsg{Owner: "Buckets", Gen: 1, Err: errors.New("fail")}, false},
		{"other tab", tab.ActionDoneMsg{Owner: "Streams", Gen: 1}, false},
		{"old connection", tab.ActionDoneMsg{Owner: "Buckets", Gen: 0}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, cmd := p.Update(tt.msg)
			assert.Equal(t, tt.reload, cmd != nil)
		})
	}
}

func TestPageRefresh(t *testing.T) {
	p := newServerPage(t, "config")
	p.buckets.SetFilterText("nothing")

	next, cmd := p.Refresh()

	assert.False(t, next.(Page).HasActiveFilter())
	require.NotNil(t, cmd)
	assert.IsType(t, bucketsLoadedMsg{}, cmd())
}

func TestPageCreateBucketEmptyName(t *testing.T) {
	d := NewPage(nil, theme.Default(), 0).createBucketDialog().Resize(100, 30)

	d, cmd := submit(d, "")

	assert.Nil(t, cmd)
	require.NotNil(t, d, "form must stay open")
	assert.Contains(t, d.View(), "Bucket name cannot be empty")
}

func TestPageCreateBucket(t *testing.T) {
	p := newServerPage(t)

	d, cmd := submit(p.createBucketDialog(), "config")
	assert.Nil(t, d, "form must close")

	done := runAction(t, cmd)
	require.NoError(t, done.Err)
	assert.Equal(t, `Bucket "config" created`, done.Success)
	_, err := p.client.BucketStatus(t.Context(), "config")
	assert.NoError(t, err)
}

var newKey = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")}

func TestPageNewKeyOpensBucketDialog(t *testing.T) {
	_, cmd := NewPage(nil, theme.Default(), 0).Update(newKey)

	require.NotNil(t, cmd)
	msg, ok := cmd().(modal.OpenMsg)
	require.True(t, ok, "expected modal.OpenMsg")
	assert.Contains(t, msg.Dialog.Resize(100, 30).View(), "New bucket")
}

func TestPageNewKeyOutsideBuckets(t *testing.T) {
	p := NewPage(nil, theme.Default(), 0)
	p.focus = FocusKeys // use your name for the other focus

	_, cmd := p.Update(newKey)

	assert.Nil(t, cmd)
}

func TestPageDeleteDialogNothingSelected(t *testing.T) {
	d, ok := NewPage(nil, theme.Default(), 0).deleteBucketDialog()

	assert.False(t, ok)
	assert.Nil(t, d)
}

func TestPageDeleteBucket(t *testing.T) {
	p := newServerPage(t, "config")

	d, ok := p.deleteBucketDialog()
	require.True(t, ok)
	assert.Contains(t, d.Resize(100, 30).View(), `"config"`)

	next, cmd := d.Update(modal.ConfirmResultMsg{Confirmed: true})
	assert.Nil(t, next)
	done := runAction(t, cmd)
	require.NoError(t, done.Err)
	assert.Equal(t, `Bucket "config" deleted`, done.Success)
	_, err := p.client.BucketStatus(t.Context(), "config")
	assert.Error(t, err)
}

var deleteKey = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")}

func TestPageDeleteKeyOpensConfirm(t *testing.T) {
	p := newServerPage(t, "orders")
	p.focus = FocusKeys

	_, cmd := p.Update(deleteKey)

	require.NotNil(t, cmd)
	msg, ok := cmd().(modal.OpenMsg)
	require.True(t, ok, "expected modal.OpenMsg")
	assert.Contains(t, msg.Dialog.Resize(100, 30).View(), `"orders"`)
}

func TestPageDeleteKeyWhileFiltering(t *testing.T) {
	p := newServerPage(t, "orders")
	next, _ := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	require.True(t, next.(Page).Filtering())

	_, cmd := next.Update(deleteKey)

	// "d" is filter text here, not a delete request.
	if cmd != nil {
		_, opened := cmd().(modal.OpenMsg)
		assert.False(t, opened)
	}
}

func TestPageOpenDelete(t *testing.T) {
	t.Run("opens confirmation for buckets", func(t *testing.T) {
		p := newServerPage(t, "orders")
		p.focus = FocusBuckets

		cmd := p.openDelete()

		require.NotNil(t, cmd)
		assert.IsType(t, modal.OpenMsg{}, cmd())
	})
	t.Run("opens confirmation for key", func(t *testing.T) {
		p := newServerPage(t, "orders")
		// Bucket 'orders' has key 'test.key'
		p.focus = FocusKeys

		cmd := p.openDelete()

		require.NotNil(t, cmd)
		assert.IsType(t, modal.OpenMsg{}, cmd())
	})

	t.Run("no buckets, buckets focused", func(t *testing.T) {
		p := newServerPage(t)
		p.focus = FocusBuckets

		assert.Nil(t, p.openDelete())
	})
}

func TestPageDeleteKeyError(t *testing.T) {
	p := newServerPage(t, "orders")
	p.focus = FocusKeys

	cmd := p.openDelete()
	require.NotNil(t, cmd)
	open, ok := cmd().(modal.OpenMsg)
	require.True(t, ok)

	// нажимаем "y"
	dialog, cmd := open.Dialog.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	require.NotNil(t, cmd)
	result, ok := cmd().(modal.ConfirmResultMsg)
	require.True(t, ok)

	// диалог получает подтверждение и возвращает действие
	_, cmd = dialog.Update(result)
	require.NotNil(t, cmd)

	p.client.Close() // DeleteKey должен упасть

	msg := cmd()
	done, ok := msg.(tab.ActionDoneMsg)
	require.True(t, ok, "got %T", msg)
	assert.Error(t, done.Err)
	assert.Equal(t, pageTitle, done.Owner)
	assert.Equal(t, 1, done.Gen)
}

func TestPageDeleteKeyDialogUnavailable(t *testing.T) {
	t.Run("no bucket selected", func(t *testing.T) {
		p := newServerPage(t) // бакетов нет

		d, ok := p.deleteBucketKeyDialog()

		assert.False(t, ok)
		assert.Nil(t, d)
	})

	t.Run("no key selected", func(t *testing.T) {
		url := startJetStreamServer(t)
		prepareKVBucket(t, url, "orders", "test.key", nil)
		client := newTestClient(t, url)
		t.Cleanup(client.Close)

		// загружаем только бакеты, команду загрузки ключей не выполняем
		p := NewPage(client, theme.Default(), 1)
		next, _ := p.Update(p.Init()())
		p = next.(Page)

		_, hasBucket := p.SelectedBucketName()
		require.True(t, hasBucket)

		d, ok := p.deleteBucketKeyDialog()

		assert.False(t, ok)
		assert.Nil(t, d)
	})
}
