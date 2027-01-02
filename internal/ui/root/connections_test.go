package root

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/config"
	"lazynats/internal/natsclient"
	"lazynats/internal/ui/connswitch"
	"lazynats/internal/ui/tab"
	"lazynats/internal/ui/theme"
)

func TestSwitchConnection(t *testing.T) {
	conns := []config.Connection{{Name: "a", URL: "nats://a:4222"}, {Name: "b", URL: "nats://b:4222"}}
	var dialErr error
	dial := func(config.Connection) (*natsclient.Client, error) {
		if dialErr != nil {
			return nil, dialErr
		}
		return &natsclient.Client{}, nil
	}
	old := &natsclient.Client{}
	m := New(old, theme.Default()).WithConnections(conns, conns[0].URL, dial)

	update := func(m Model, msg tea.Msg) (Model, tea.Cmd) {
		next, cmd := m.Update(msg)
		return next.(Model), cmd
	}
	choose := func(m Model) Model {
		m, _ = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
		require.NotNil(t, m.dialog)
		m, _ = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
		m, cmd := update(m, tea.KeyMsg{Type: tea.KeyEnter})
		m, cmd = update(m, cmd()) // picker answer
		m, cmd = update(m, cmd()) // connection request
		m, _ = update(m, cmd())   // dial result
		return m
	}

	dialErr = errors.New("unreachable")
	m = choose(m)
	assert.Same(t, old, m.Client(), "failed switch keeps the old connection")
	assert.True(t, m.bannerDanger)

	dialErr = nil
	m = choose(m)
	assert.NotSame(t, old, m.Client())
	assert.Equal(t, conns[1].URL, m.conns.Current())
	assert.Equal(t, 1, m.gen)

	m, _ = update(m, tab.ActionDoneMsg{Gen: 0, Err: errors.New("stale")})
	assert.NotEqual(t, "stale", m.banner)
}

// Loads started before a server switch must not reach the new pages.
func TestStaleLoadsAreDropped(t *testing.T) {
	m := newTestModel(t)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})

	// The commands capture the old client and generation 0.
	batch, ok := m.Init()().(tea.BatchMsg)
	require.True(t, ok)

	// Switch servers. This closes the old client.
	next := natsclient.NewNatsClient(t)
	m, _ = send(t, m, connswitch.ResultMsg{Client: next})
	require.Equal(t, 1, m.gen)

	// Run the old commands now: they fail on the closed connection.
	for _, load := range batch {
		msg := load()
		require.Implements(t, (*tab.Scoped)(nil), msg)

		var cmd tea.Cmd
		m, cmd = send(t, m, msg)
		assert.Nil(t, cmd, "%T", msg)
	}

	// Neither tab shows the error of the old connection.
	for i := range m.pages {
		m.active = i
		assert.NotContains(t, m.View(), "Error:")
	}
}
