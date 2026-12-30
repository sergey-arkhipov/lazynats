package streamsview

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/modal"
	"lazynats/internal/ui/statusbar"
	"lazynats/internal/ui/tab"
	"lazynats/internal/ui/theme"
)

// newBucketPage returns a page connected to an embedded server that has the
// given streams, with the list already loaded.
func newBucketPage(t *testing.T, streams ...string) Page {
	t.Helper()
	client := natsclient.NewNatsClient(t)
	for _, name := range streams {
		natsclient.PrepareStream(t, client, name, name+".new", nil)
	}
	t.Cleanup(client.Close)

	p := NewPage(client, theme.Default(), 1)
	next, _ := p.Update(p.Init()())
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
	assert.Equal(t, "Streams", done.Owner)
	assert.Equal(t, 1, done.Gen)
	return done
}

func TestNewPage(t *testing.T) {
	p := NewPage(nil, theme.Default(), 1)

	assert.Equal(t, "Streams", p.Title())
	assert.Equal(t, 1, p.gen)
}

func TestPageHints(t *testing.T) {
	p := NewPage(nil, theme.Default(), 0)

	assert.Equal(t, statusbar.ListHints(), p.Hints())

	p.focus = FocusSubjects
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
		{"own success", tab.ActionDoneMsg{Owner: "Streams", Gen: 1}, true},
		{"own error", tab.ActionDoneMsg{Owner: "Streams", Gen: 1, Err: errors.New("fail")}, false},
		{"other tab", tab.ActionDoneMsg{Owner: "Buckets", Gen: 1}, false},
		{"old connection", tab.ActionDoneMsg{Owner: "Streams", Gen: 0}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, cmd := p.Update(tt.msg)
			assert.Equal(t, tt.reload, cmd != nil)
		})
	}
}

func TestPageRefresh(t *testing.T) {
	p := newBucketPage(t, "orders")
	p.streams.SetFilterText("nothing")

	next, cmd := p.Refresh()

	assert.False(t, next.(Page).HasActiveFilter())
	require.NotNil(t, cmd)
	assert.IsType(t, streamsLoadedMsg{}, cmd())
}

func TestPageCreateDialogValidation(t *testing.T) {
	tests := []struct {
		name, stream, subjects, want string
	}{
		{"empty name", "", "orders.*", "stream name cannot be empty"},
		{"empty subjects", "orders", "", "at least one subject is required"},
		{"only separators", "orders", " , ,", "at least one subject is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewPage(nil, theme.Default(), 0).createStreamDialog().Resize(100, 30)

			d, cmd := submit(d, tt.stream, tt.subjects)

			assert.Nil(t, cmd)
			require.NotNil(t, d, "form must stay open")
			assert.Contains(t, d.View(), tt.want)
		})
	}
}

func TestPageCreateStream(t *testing.T) {
	p := newBucketPage(t)

	d, cmd := submit(p.createStreamDialog(), "orders", "orders.new, orders.paid")
	assert.Nil(t, d, "form must close")

	done := runAction(t, cmd)
	require.NoError(t, done.Err)
	assert.Equal(t, `Stream "orders" created`, done.Success)

	info, err := p.client.StreamInfo(t.Context(), "orders")
	require.NoError(t, err)
	assert.Equal(t, []string{"orders.new", "orders.paid"}, info.Config.Subjects)
}

var newKey = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")}

func TestPageNewKeyOpensStreamDialog(t *testing.T) {
	_, cmd := NewPage(nil, theme.Default(), 0).Update(newKey)

	require.NotNil(t, cmd)
	msg, ok := cmd().(modal.OpenMsg)
	require.True(t, ok, "expected modal.OpenMsg")
	assert.Contains(t, msg.Dialog.Resize(100, 30).View(), "New stream")
}

func TestPageNewKeyOutsideStreams(t *testing.T) {
	p := NewPage(nil, theme.Default(), 0)
	p.focus = FocusSubjects

	_, cmd := p.Update(newKey)

	assert.Nil(t, cmd)
}

func TestPageDeleteDialogNothingSelected(t *testing.T) {
	d, ok := NewPage(nil, theme.Default(), 0).deleteStreamDialog()

	assert.False(t, ok)
	assert.Nil(t, d)
}

func TestPageOpenDelete(t *testing.T) {
	t.Run("opens confirmation for stream", func(t *testing.T) {
		p := newBucketPage(t, "orders")
		p.focus = FocusStreams

		cmd := p.openDelete()

		require.NotNil(t, cmd)
		assert.IsType(t, modal.OpenMsg{}, cmd())
	})

	t.Run("no streams", func(t *testing.T) {
		p := newBucketPage(t)
		p.focus = FocusStreams

		assert.Nil(t, p.openDelete())
	})

	t.Run("other view focused", func(t *testing.T) {
		p := newBucketPage(t, "orders")
		p.focus = FocusSubjects

		assert.Nil(t, p.openDelete())
	})
}

func TestPageDeleteStream(t *testing.T) {
	p := newBucketPage(t, "orders")

	d, ok := p.deleteStreamDialog()
	require.True(t, ok)

	_, cmd := d.Update(modal.ConfirmResultMsg{Confirmed: true})
	done := runAction(t, cmd)
	require.NoError(t, done.Err)

	_, err := p.client.StreamInfo(t.Context(), "orders")
	assert.Error(t, err)
}

func TestSplitSubjects(t *testing.T) {
	assert.Equal(t, []string{"a.*", "b.>"}, splitSubjects(" a.* , ,b.>,"))
	assert.Empty(t, splitSubjects("  "))
}

var deleteKey = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")}

func TestPageDeleteKeyOpensConfirm(t *testing.T) {
	p := newBucketPage(t, "orders")

	_, cmd := p.Update(deleteKey)

	require.NotNil(t, cmd)
	msg, ok := cmd().(modal.OpenMsg)
	require.True(t, ok, "expected modal.OpenMsg")
	assert.Contains(t, msg.Dialog.Resize(100, 30).View(), `"orders"`)
}

func TestPageDeleteKeyWhileFiltering(t *testing.T) {
	p := newBucketPage(t, "orders")
	next, _ := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	require.True(t, next.(Page).Filtering())

	_, cmd := next.Update(deleteKey)

	// "d" is filter text here, not a delete request.
	if cmd != nil {
		_, opened := cmd().(modal.OpenMsg)
		assert.False(t, opened)
	}
}
