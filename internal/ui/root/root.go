// Package root is the root tea.Model of the application: tab switching,
// global hotkeys, the active dialog and overall layout.
//
// Root only routes messages and composes the screen. The rest lives elsewhere:
//   - streamsview, bucketsview: tab contents, create/delete dialogs, hints;
//   - tab: the Page interface that every tab implements;
//   - modal: dialogs that keep their own state and react to the answer;
//   - connswitch: the server list and background dialing;
//   - statusbar: connection status and key hints.
package root

import (
	"fmt"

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

// contentChrome is the number of rows reserved around the tab content
// for the tab header, the banner and the status bar.
const contentChrome = 5

// tabCount must match the number of pages returned by newPages.
const tabCount = 2

// Model is the root application model. Bubble Tea passes it by value:
// Update works on a copy and returns it.
type Model struct {
	client *natsclient.Client // current connection, replaced on server switch
	theme  theme.Theme        // colors and styles, shared with all children
	global keys.GlobalKeyMap  // hotkeys that work on every tab

	pages  [tabCount]tab.Page // top-level tabs, in header order
	active int                // index of the visible tab in pages
	status statusbar.Model    // bottom bar
	dialog modal.Dialog       // open modal window, nil if none
	conns  connswitch.Model   // server switching, zero value = disabled
	gen    int                // connection generation, drops stale results

	banner       string // one-line message above the status bar
	bannerDanger bool   // true if the banner reports an error

	width, height int // terminal size from the last tea.WindowSizeMsg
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

// newPages creates the tabs for a connection. It is called at startup and
// after every server switch.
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

// Update routes a message to its receiver.
//
// Before routing it drops results that belong to a previous connection.
// Switching servers does not block Update and does not cancel commands that
// are already running, so a request sent to the old server may finish after
// the switch. Messages are routed by type, not to the page instance that
// asked for them, so the new pages would accept such a result as their own:
// they would show data or errors of the old server.
//
// handleConnected increments m.gen on every successful switch. A command
// captures the generation when it is created and puts it into its result.
// A message takes part in this check by implementing tab.Scoped; any other
// message passes through. A new message type that carries server data must
// implement tab.Scoped, otherwise it is not filtered.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// A stale result: ignore it before any page or dialog can see it.
	if s, ok := msg.(tab.Scoped); ok && s.Generation() != m.gen {
		return m, nil
	}

	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case tea.KeyMsg:
		// Keys go to exactly one receiver: the dialog or the active tab.
		cmd = m.handleKey(msg)
	case modal.OpenMsg:
		m.open(msg.Dialog)
	case connswitch.RequestMsg:
		// Dialing runs in the background, the UI stays usable meanwhile.
		cmd = m.dial(msg)
	case connswitch.ResultMsg:
		cmd = m.handleConnected(msg)
	case tab.ActionDoneMsg:
		m.showResult(msg)
		// The tab that started the action reloads its list.
		cmd = m.broadcast(msg)
	default:
		// Load results, ticks and dialog answers. They are not limited to
		// the active tab: a hidden one may be waiting for its data too.
		cmd = m.broadcast(msg)
	}
	return m, cmd
}

func (m *Model) resize(width, height int) {
	m.width, m.height = width, height
	m.status.SetWidth(width)
	if m.dialog != nil {
		m.dialog = m.dialog.Resize(width, height)
	}
	m.resizePages()
}

// handleKey sends a key to exactly one receiver.
func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	if m.dialog != nil {
		return m.updateDialog(msg)
	}
	if !m.pages[m.active].Filtering() {
		if cmd, handled := m.handleGlobalKey(msg); handled {
			return cmd
		}
	}
	var cmd tea.Cmd
	m.pages[m.active], cmd = m.pages[m.active].Update(msg)
	return cmd
}

func (m *Model) dial(msg connswitch.RequestMsg) tea.Cmd {
	m.banner, m.bannerDanger = fmt.Sprintf("Connecting to %s...", msg.Conn.Name), false
	var cmd tea.Cmd
	m.conns, cmd = m.conns.Dial(msg.Conn)
	return cmd
}

func (m *Model) showResult(msg tab.ActionDoneMsg) {
	m.banner, m.bannerDanger = msg.Success, false
	if msg.Err != nil {
		m.banner, m.bannerDanger = msg.Err.Error(), true
	}
}

// broadcast forwards a message to the dialog and all tabs.
func (m *Model) broadcast(msg tea.Msg) tea.Cmd {
	cmds := []tea.Cmd{m.updateDialog(msg)}
	for i := range m.pages {
		var cmd tea.Cmd
		m.pages[i], cmd = m.pages[i].Update(msg)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// handleGlobalKey runs a global hotkey. It returns false for any other key,
// which then goes to the active tab. The receiver is a pointer so that changes
// stay in the copy of the model that Update returns.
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
		m.banner = ""
		m.pages[m.active], cmd = m.pages[m.active].Refresh()
		return cmd, true
	case bkey.Matches(msg, m.global.Connections) && m.conns.Enabled():
		m.open(m.conns.Dialog())
	default:
		return nil, false
	}
	return nil, true
}

// switchTab moves delta tabs forward or back, wrapping around.
func (m *Model) switchTab(delta int) {
	m.active = (m.active + delta + tabCount) % tabCount
	m.banner = ""
}

// open shows a dialog sized to the terminal and clears the banner.
func (m *Model) open(d modal.Dialog) {
	m.banner = ""
	m.dialog = d.Resize(m.width, m.height)
}

// updateDialog passes a message to the open dialog, if any.
// The dialog closes itself by returning nil.
func (m *Model) updateDialog(msg tea.Msg) tea.Cmd {
	if m.dialog == nil {
		return nil
	}
	var cmd tea.Cmd
	m.dialog, cmd = m.dialog.Update(msg)
	return cmd
}

// resizePages gives every tab, visible or not, the area left for content.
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
	// Stop bucket watcher
	for _, p := range m.pages {
		if s, ok := p.(interface{ StopWatch() }); ok {
			s.StopWatch()
		}
	}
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

	return lipgloss.JoinVertical(lipgloss.Left,
		m.renderTabs(),
		m.pages[m.active].View(),
		bannerLine,
		status.View(),
	)
}

// renderTabs draws the header line and highlights the active tab.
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
