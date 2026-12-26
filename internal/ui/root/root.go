// Package root is the root tea.Model of the application: tab switching,
// global hotkeys, the active dialog and overall layout.
package root

import (
	"fmt"
	"strings"

	bkey "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"lazynats/internal/config"
	"lazynats/internal/natsclient"
	"lazynats/internal/ui/bucketsview"
	"lazynats/internal/ui/connswitch"
	"lazynats/internal/ui/keys"
	"lazynats/internal/ui/modal"
	"lazynats/internal/ui/statusbar"
	"lazynats/internal/ui/streamsview"
	"lazynats/internal/ui/tab"
	"lazynats/internal/ui/theme"
)

// contentChrome is the number of rows taken by the tab header and status bar.
const contentChrome = 5

const tabCount = 2

// Model is the root application model.
type Model struct {
	client *natsclient.Client
	theme  theme.Theme
	global keys.GlobalKeyMap

	pages  [tabCount]tab.Page
	active int
	status statusbar.Model
	dialog modal.Dialog // nil if no dialog is open
	conns  connswitch.Model
	gen    int // bumped on every successful switch

	banner       string
	bannerDanger bool

	width, height int
}

// New builds the root model from an established NATS connection.
func New(client *natsclient.Client, th theme.Theme) Model {
	m := Model{
		client: client,
		theme:  th,
		global: keys.DefaultGlobal(),
		pages:  newPages(client, th, 0),
		status: statusbar.New(th),
	}
	m.status.SetConnection(true, client.ConnectedURL())
	return m
}

func newPages(client *natsclient.Client, th theme.Theme, gen int) [tabCount]tab.Page {
	return [tabCount]tab.Page{
		streamsview.NewPage(client, th, gen),
		bucketsview.NewPage(client, th, gen),
	}
}

// WithConnections enables switching between servers.
func (m Model) WithConnections(conns []config.Connection, currentURL string, dial connswitch.DialFunc) Model {
	m.conns = connswitch.New(m.theme, conns, currentURL, dial)
	return m
}

// Client returns the current NATS client.
func (m Model) Client() *natsclient.Client { return m.client }

// Init starts loading data for all tabs.
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	for _, p := range m.pages {
		cmds = append(cmds, p.Init())
	}
	return tea.Batch(cmds...)
}

// Update is the main message dispatcher.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.status.SetWidth(msg.Width)
		if m.dialog != nil {
			m.dialog = m.dialog.Resize(msg.Width, msg.Height)
		}
		m.resizePages()
		return m, nil

	case tea.KeyMsg:
		// Keys go to exactly one receiver: the dialog, a global hotkey
		// or the active tab.
		if m.dialog != nil {
			return m, m.updateDialog(msg)
		}
		if !m.pages[m.active].Filtering() {
			if cmd, handled := m.handleGlobalKey(msg); handled {
				return m, cmd
			}
		}
		var cmd tea.Cmd
		m.pages[m.active], cmd = m.pages[m.active].Update(msg)
		return m, cmd

	case connswitch.RequestMsg:
		m.banner, m.bannerDanger = fmt.Sprintf("Connecting to %s...", msg.Conn.Name), false
		var cmd tea.Cmd
		m.conns, cmd = m.conns.Dial(msg.Conn)
		return m, cmd

	case connswitch.ResultMsg:
		return m, m.handleConnected(msg)

	case tab.ActionDoneMsg:
		if msg.Gen != m.gen {
			return m, nil
		}
		m.banner, m.bannerDanger = msg.Success, false
		if msg.Err != nil {
			m.banner, m.bannerDanger = msg.Err.Error(), true
		}
	}

	// Everything else (load results, ticks, dialog answers) is scoped by
	// message type, so it is safe to forward it to the dialog and all tabs.
	cmds := []tea.Cmd{m.updateDialog(msg)}
	for i := range m.pages {
		var cmd tea.Cmd
		m.pages[i], cmd = m.pages[i].Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

// handleGlobalKey reports whether the key was a global hotkey.
func (m *Model) handleGlobalKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch {
	case bkey.Matches(msg, m.global.Quit):
		return tea.Quit, true
	case bkey.Matches(msg, m.global.NextTab):
		m.switchTab(1)
	case bkey.Matches(msg, m.global.PrevTab):
		m.switchTab(-1)
	case bkey.Matches(msg, m.global.Refresh):
		var cmd tea.Cmd
		m.pages[m.active], cmd = m.pages[m.active].Refresh()
		return cmd, true
	case bkey.Matches(msg, m.global.Connections) && m.conns.Enabled():
		m.open(m.conns.Dialog())
	case bkey.Matches(msg, m.global.New):
		m.open(m.pages[m.active].CreateDialog())
	case bkey.Matches(msg, m.global.Delete):
		m.banner = ""
		if d, ok := m.pages[m.active].DeleteDialog(); ok {
			m.open(d)
		}
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) switchTab(delta int) {
	m.active = (m.active + delta + tabCount) % tabCount
	m.banner = ""
}

func (m *Model) open(d modal.Dialog) {
	m.banner = ""
	m.dialog = d.Resize(m.width, m.height)
}

func (m *Model) updateDialog(msg tea.Msg) tea.Cmd {
	if m.dialog == nil {
		return nil
	}
	var cmd tea.Cmd
	m.dialog, cmd = m.dialog.Update(msg)
	return cmd
}

func (m *Model) resizePages() {
	height := max(m.height-contentChrome, 0)
	for i := range m.pages {
		m.pages[i] = m.pages[i].Resize(m.width, height)
	}
}

// handleConnected swaps the client. The old connection stays in use until
// the new one succeeds.
func (m *Model) handleConnected(msg connswitch.ResultMsg) tea.Cmd {
	conns, fresh := m.conns.Accept(msg)
	m.conns = conns
	if !fresh {
		return nil
	}
	if msg.Err != nil {
		m.banner, m.bannerDanger = msg.Err.Error(), true
		return nil
	}

	// Dialogs opened while dialing refer to the old server.
	m.dialog = nil
	m.client.Close()
	m.client = msg.Client

	// Fresh pages drop the lists, filters and content of the old server.
	m.gen++
	m.pages = newPages(m.client, m.theme, m.gen)
	m.resizePages()

	m.status.SetConnection(true, m.client.ConnectedURL())
	m.banner, m.bannerDanger = fmt.Sprintf("Connected to %s", msg.Conn.Name), false
	return m.Init()
}

// View renders tabs, active tab content, banner and status bar,
// or a dialog on top of everything.
func (m Model) View() string {
	if m.dialog != nil {
		return m.dialog.View()
	}

	bannerLine := ""
	if m.banner != "" {
		style := m.theme.Success
		if m.bannerDanger {
			style = m.theme.Danger
		}
		bannerLine = style.Padding(0, 1).Render(m.banner)
	}

	status := m.status // a copy: hints are derived from the active tab
	status.SetHints(m.pages[m.active].Hints())

	return clampHeight(lipgloss.JoinVertical(lipgloss.Left,
		m.renderTabs(),
		m.pages[m.active].View(),
		bannerLine,
		status.View(),
	), m.height)
}

func (m Model) renderTabs() string {
	rendered := make([]string, len(m.pages))
	for i, p := range m.pages {
		style := m.theme.Muted.Padding(0, 2)
		if i == m.active {
			style = m.theme.Title.Padding(0, 2).Underline(true)
		}
		rendered[i] = style.Render(p.Title())
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, rendered...)
}

func clampHeight(s string, height int) string {
	if height <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= height {
		return s
	}
	return strings.Join(lines[:height], "\n")
}
