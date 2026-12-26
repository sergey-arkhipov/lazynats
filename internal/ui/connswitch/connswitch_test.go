package connswitch

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/config"
	"lazynats/internal/natsclient"
	"lazynats/internal/ui/modal"
	"lazynats/internal/ui/theme"
)

var conns = []config.Connection{{Name: "a", URL: "nats://a:4222"}, {Name: "b", URL: "nats://b:4222"}}

func newModel(dial DialFunc) Model {
	return New(theme.Default(), conns, conns[1].URL, dial)
}

func okDial(config.Connection) (*natsclient.Client, error) { return &natsclient.Client{}, nil }

func dial(t *testing.T, m Model, conn config.Connection) (Model, ResultMsg) {
	t.Helper()
	m, cmd := m.Dial(conn)
	msg, ok := cmd().(ResultMsg)
	require.True(t, ok)
	return m, msg
}

func TestEnabled(t *testing.T) {
	assert.False(t, Model{}.Enabled())
	assert.True(t, newModel(okDial).Enabled())
}

func TestPickerChoice(t *testing.T) {
	d := newModel(okDial).Dialog().Resize(100, 30)
	assert.Contains(t, d.View(), "b (current)")

	_, cmd := d.Update(modal.PickerSelectedMsg{Index: 0})
	require.NotNil(t, cmd)
	assert.Equal(t, RequestMsg{Conn: conns[0]}, cmd())

	for _, index := range []int{-1, len(conns)} {
		_, cmd = d.Update(modal.PickerSelectedMsg{Index: index})
		assert.Nil(t, cmd, "index %d", index)
	}
}

func TestNewURLForm(t *testing.T) {
	form, _ := newModel(okDial).Dialog().Resize(100, 30).Update(modal.PickerNewMsg{})

	next, cmd := form.Update(modal.FormSubmittedMsg{Values: []string{""}})
	assert.Nil(t, cmd)
	require.NotNil(t, next)
	assert.Contains(t, next.View(), "URL cannot be empty")

	next, cmd = form.Update(modal.FormSubmittedMsg{Values: []string{"nats://user:pass@c:4222"}})
	assert.Nil(t, next)
	msg, ok := cmd().(RequestMsg)
	require.True(t, ok)
	assert.Equal(t, "nats://user:pass@c:4222", msg.Conn.URL)
	assert.NotContains(t, msg.Conn.Name, "pass", "password must not be shown")
}

func TestDialError(t *testing.T) {
	boom := errors.New("unreachable")
	m := newModel(func(config.Connection) (*natsclient.Client, error) { return nil, boom })

	m, msg := dial(t, m, conns[0])
	m, fresh := m.Accept(msg)

	assert.True(t, fresh)
	assert.ErrorIs(t, msg.Err, boom)
	assert.Equal(t, conns[1].URL, m.Current(), "failed switch keeps the old server")
}

func TestSupersededResult(t *testing.T) {
	m := newModel(okDial)
	m, first := dial(t, m, conns[0])
	m, _ = dial(t, m, conns[1])

	m, fresh := m.Accept(first)

	assert.False(t, fresh)
	assert.Equal(t, conns[1].URL, m.Current())

	// A superseded failure has no client to close.
	_, fresh = m.Accept(ResultMsg{Err: errors.New("late")})
	assert.False(t, fresh)
}

func TestAcceptRemembersNewServerOnce(t *testing.T) {
	added := config.Connection{Name: "c", URL: "nats://c:4222"}
	m := newModel(okDial)

	for range 2 {
		var msg ResultMsg
		m, msg = dial(t, m, added)
		m, _ = m.Accept(msg)
	}

	assert.Equal(t, added.URL, m.Current())
	assert.Len(t, m.conns, 3)
	assert.Len(t, conns, 2, "the caller's slice is not modified")
}
