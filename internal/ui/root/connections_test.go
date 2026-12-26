package root

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/config"
	"lazynats/internal/natsclient"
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
