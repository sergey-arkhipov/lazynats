package streamsview

import (
	"errors"
	"testing"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/theme"
)

func key(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var errBoom = errors.New("boom")

func TestLoadErrorsAreShown(t *testing.T) {
	tests := map[string]tea.Msg{
		"streams":   streamsLoadedMsg{err: errBoom},
		"info":      streamInfoLoadedMsg{err: errBoom},
		"consumers": streamConsumersLoadedMsg{err: errBoom},
		"messages":  messagesLoadedMsg{subject: "a", err: errBoom},
	}
	for name, msg := range tests {
		t.Run(name, func(t *testing.T) {
			m := newTestModel()
			m.mode = modeContent

			m, cmd := m.Update(msg)

			assert.Nil(t, cmd)
			// A messages error stays inside the content panel.
			if name == "messages" {
				assert.NoError(t, m.err)
				assert.Contains(t, m.content.Body(), "boom")
			} else {
				assert.ErrorIs(t, m.err, errBoom)
				assert.Contains(t, m.View(), "boom")
			}
		})
	}
}

// Results requested through a previous connection are ignored.
func TestStaleResultsAreIgnored(t *testing.T) {
	for _, msg := range []tea.Msg{
		streamsLoadedMsg{err: errBoom},
		streamInfoLoadedMsg{err: errBoom},
		streamConsumersLoadedMsg{err: errBoom},
		messagesLoadedMsg{err: errBoom},
	} {
		m := newTestModel()
		m.SetGeneration(1)

		m, cmd := m.Update(msg)

		assert.Nil(t, cmd, "%T", msg)
		assert.NoError(t, m.err, "%T", msg)
		assert.Empty(t, m.content.Body(), "%T", msg)
	}
}

func TestNothingSelected(t *testing.T) {
	m := newTestModel()
	enter := map[string]func() (Model, tea.Cmd){
		"info":      m.enterStreamInfoMode,
		"consumers": m.enterStreamConsumersMode,
		"messages":  m.enterContentMode,
	}
	for name, fn := range enter {
		next, cmd := fn()
		assert.Nil(t, cmd, name)
		assert.False(t, next.InContentMode(), name)
	}

	// A stream without a selected subject.
	m.streams.SetItems([]list.Item{streamItem{}})
	next, cmd := m.enterContentMode()
	assert.Nil(t, cmd)
	assert.False(t, next.InContentMode())
}

func TestKeysGoToFilterInput(t *testing.T) {
	for _, focus := range []Focus{FocusStreams, FocusSubjects} {
		m := newTestModel()
		m.focus = focus
		m.streams.SetItems([]list.Item{streamItem{}})
		m.subjects.SetItems([]list.Item{subjectItem{subject: "a"}})

		m, _ = m.Update(key("/"))
		require.True(t, m.Filtering())
		m, _ = m.Update(key("c")) // a hotkey outside the filter

		assert.False(t, m.InContentMode())
		filtered := m.streams
		if focus == FocusSubjects {
			filtered = m.subjects
		}
		assert.Equal(t, "c", filtered.FilterValue())
	}
}

func TestConsumersKey(t *testing.T) {
	url := startJetStreamServer(t)
	prepareStream(t, url, "orders", "orders.new", nil)
	client := newTestClient(t, url)
	t.Cleanup(client.Close)

	m := New(client, theme.Default())
	m.SetSize(100, 30)
	m, _ = m.Update(m.Init()())

	m, cmd := m.Update(key("c"))
	require.True(t, m.InContentMode())
	require.NotNil(t, cmd)

	m, _ = m.Update(cmd())
	assert.NoError(t, m.err)
	assert.Contains(t, m.content.Body(), "No consumers found.")
}

func TestFormatSeveralMessages(t *testing.T) {
	out := formatMessages([]natsclient.Message{{Sequence: 1}, {Sequence: 2}})

	assert.Contains(t, out, "\n\n#2")
}

func TestFormatIdleConsumer(t *testing.T) {
	out := formatConsumers([]natsclient.ConsumerInfo{{Name: "idle"}}, theme.Default())

	assert.Contains(t, out, "idle")
	assert.Contains(t, out, "filters: -")
	assert.Contains(t, out, "last: -")
}
