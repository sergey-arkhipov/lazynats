// Package connswitch holds the state of switching between NATS servers:
// the list of connections, the picker dialog and background dialing.
package connswitch

import (
	"errors"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"lazynats/internal/config"
	"lazynats/internal/natsclient"
	"lazynats/internal/ui/modal"
	"lazynats/internal/ui/theme"
)

// DialFunc opens a new NATS connection.
type DialFunc func(config.Connection) (*natsclient.Client, error)

// RequestMsg is sent when the user has chosen a server.
type RequestMsg struct{ Conn config.Connection }

// ResultMsg is the result of dialing.
type ResultMsg struct {
	attempt int
	Conn    config.Connection
	Client  *natsclient.Client
	Err     error
}

// Model is the connection switcher. The zero value is disabled.
type Model struct {
	theme   theme.Theme
	conns   []config.Connection
	current string
	dial    DialFunc
	attempt int // latest switch attempt
}

// New creates an enabled switcher.
func New(th theme.Theme, conns []config.Connection, current string, dial DialFunc) Model {
	return Model{theme: th, conns: slices.Clone(conns), current: current, dial: dial}
}

// Enabled reports whether switching is possible.
func (m Model) Enabled() bool { return m.dial != nil }

// Current returns the URL of the server in use.
func (m Model) Current() string { return m.current }

// Dialog returns the server picker.
func (m Model) Dialog() modal.Dialog {
	items := make([]modal.PickerItem, len(m.conns))
	current := 0
	for i, c := range m.conns {
		items[i] = modal.PickerItem{Title: c.Name, Detail: natsclient.RedactURL(c.URL)}
		if c.URL == m.current {
			items[i].Current = true
			current = i
		}
	}
	conns := m.conns
	return modal.PickerDialog(
		modal.NewPicker(m.theme, "Connections", items, current),
		func(i int) tea.Cmd {
			if i < 0 || i >= len(conns) {
				return nil
			}
			return request(conns[i])
		},
		m.newDialog,
	)
}

func (m Model) newDialog() modal.Dialog {
	form := modal.NewForm(m.theme, "New connection", "enter — connect · esc — cancel",
		[]modal.FieldSpec{{Label: "NATS URL", Placeholder: "nats://user:pass@host:4222"}})
	return modal.FormDialog(form, func(values []string) (tea.Cmd, error) {
		url := values[0]
		if url == "" {
			return nil, errors.New("URL cannot be empty")
		}
		return request(config.Connection{Name: natsclient.RedactURL(url), URL: url}), nil
	})
}

func request(conn config.Connection) tea.Cmd {
	return func() tea.Msg { return RequestMsg{Conn: conn} }
}

// Dial connects in the background.
func (m Model) Dial(conn config.Connection) (Model, tea.Cmd) {
	m.attempt++
	attempt, dial := m.attempt, m.dial
	return m, func() tea.Msg {
		client, err := dial(conn)
		return ResultMsg{attempt: attempt, Conn: conn, Client: client, Err: err}
	}
}

// Accept processes a dial result. It returns false for a result superseded by
// a newer choice, closing its connection.
func (m Model) Accept(msg ResultMsg) (Model, bool) {
	if msg.attempt != m.attempt {
		if msg.Client != nil {
			msg.Client.Close()
		}
		return m, false
	}
	if msg.Err == nil {
		m.current = msg.Conn.URL
		if !slices.ContainsFunc(m.conns, func(c config.Connection) bool { return c.URL == msg.Conn.URL }) {
			m.conns = append(slices.Clip(m.conns), msg.Conn)
		}
	}
	return m, true
}
