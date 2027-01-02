// Package streamsview package implements the "Streams" tab: a list of streams on the left,
// and the subjects of the selected stream on the right. Pressing Enter on a subject
// replaces the right panel with a view of the latest messages (contentview); Esc goes back.
package streamsview

import (
	"context"
	"fmt"
	"strings"
	"time"

	bkey "github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nats-io/nats.go/jetstream"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/contentview"
	"lazynats/internal/ui/format"
	"lazynats/internal/ui/keys"
	"lazynats/internal/ui/panel"
	"lazynats/internal/ui/theme"
	"lazynats/internal/ui/wrapdelegate"
)

const (
	defaultTimeout   = 5 * time.Second
	messagesLimit    = 50
	fetchMessagesTTL = 10 * time.Second
)

// Focus — which of the two panels is active (relevant in list mode).
type Focus int

// FocusStreams FocusSubjects - enum
const (
	FocusStreams Focus = iota
	FocusSubjects
)

// mode — right panel - subjects or messages (content)
type mode = panel.Mode

const (
	modeList    = panel.ModeList
	modeContent = panel.ModeContent
)

// --- list.Item  ---------------------------------------------

type streamItem struct {
	summary natsclient.StreamSummary
}

func (i streamItem) Title() string { return i.summary.Name }
func (i streamItem) Description() string {
	return fmt.Sprintf("%d subj · %d msgs", len(i.summary.Subjects), i.summary.Messages)
}
func (i streamItem) FilterValue() string { return i.summary.Name }

type subjectItem struct {
	subject string
}

func (i subjectItem) Title() string       { return i.subject }
func (i subjectItem) Description() string { return "" }
func (i subjectItem) FilterValue() string { return i.subject }

// --- messages ----------------------------------------------------------

type streamsLoadedMsg struct {
	gen   int
	items []natsclient.StreamSummary
	err   error
}

func (m streamsLoadedMsg) Generation() int { return m.gen }

type messagesLoadedMsg struct {
	gen     int
	stream  string
	subject string
	items   []natsclient.Message
	err     error
}

func (m messagesLoadedMsg) Generation() int { return m.gen }

type streamInfoLoadedMsg struct {
	gen  int
	name string
	info *jetstream.StreamInfo
	err  error
}

func (m streamInfoLoadedMsg) Generation() int { return m.gen }

type streamConsumersLoadedMsg struct {
	gen          int
	name         string
	consumerInfo []natsclient.ConsumerInfo
	err          error
}

func (m streamConsumersLoadedMsg) Generation() int { return m.gen }

// SelectedStreamMsg move up when stream selected.
type SelectedStreamMsg struct {
	Name string
}

// --- model ---------------------------------------------------------------

// Model — tab Streams state.
type Model struct {
	client *natsclient.Client
	theme  theme.Theme
	keys   keys.ListKeyMap

	streams  list.Model
	subjects list.Model
	content  contentview.Model

	focus Focus
	mode  mode

	width, height int
	layout        panel.Layout

	loadingMessages bool
	err             error

	gen int // connection generation
}

// New  Streams model tab
func New(client *natsclient.Client, th theme.Theme) Model {
	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color(th.Palette.SelectionFg)).
		BorderForeground(lipgloss.Color(th.Palette.BorderFocus))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color(th.Palette.Muted)).
		BorderForeground(lipgloss.Color(th.Palette.BorderFocus))

	streams := list.New(nil, wrapdelegate.New(th, true), 0, 0)
	streams.Title = "Streams"
	streams.SetShowStatusBar(true)
	streams.SetFilteringEnabled(true)
	streams.Styles.Title = th.Title
	streams.DisableQuitKeybindings()
	// streams.SetShowHelp(false)

	subjects := list.New(nil, wrapdelegate.New(th, false), 0, 0)
	subjects.Title = "Subjects"
	subjects.SetShowStatusBar(true)
	subjects.SetFilteringEnabled(true)
	subjects.Styles.Title = th.Title
	subjects.DisableQuitKeybindings()
	// subjects.SetShowHelp(true)
	// subjects.Paginator.Type = 0

	return Model{
		client:   client,
		theme:    th,
		keys:     keys.DefaultList(),
		streams:  streams,
		subjects: subjects,
		content:  contentview.New(th),
		focus:    FocusStreams,
		mode:     modeList,
	}
}

// Init run initial streams list.
func (m Model) Init() tea.Cmd {
	return m.loadStreamsCmd()
}

// ResetFilter clears any active filter on the streams list.
func (m *Model) ResetFilter() {
	m.streams.ResetFilter()
	m.subjects.ResetFilter()
}

func (m Model) loadStreamsCmd() tea.Cmd {
	client, gen := m.client, m.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()

		items, err := client.ListStreams(ctx)
		return streamsLoadedMsg{gen: gen, items: items, err: err}
	}
}

func (m Model) loadMessagesCmd(stream, subject string) tea.Cmd {
	client, gen := m.client, m.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), fetchMessagesTTL)
		defer cancel()

		items, err := client.FetchLastMessages(ctx, stream, subject, messagesLimit)
		return messagesLoadedMsg{gen: gen, stream: stream, subject: subject, items: items, err: err}
	}
}

func (m Model) loadStreamInfoCmd(name string) tea.Cmd {
	client, gen := m.client, m.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()

		info, err := client.StreamInfo(ctx, name)
		return streamInfoLoadedMsg{gen: gen, name: name, info: info, err: err}
	}
}

func (m Model) loadStreamConsumersCmd(name string) tea.Cmd {
	client, gen := m.client, m.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()

		consumers, err := client.ConsumerList(ctx, name)
		return streamConsumersLoadedMsg{gen: gen, name: name, consumerInfo: consumers, err: err}
	}
}

// SetSize  set layout window size.
func (m *Model) SetSize(width, height int) {
	m.width, m.height = width, height
	m.layout = panel.Split(m.theme.PanelBorder, width, height)

	m.streams.SetSize(m.layout.LeftW, m.layout.LeftH)
	m.subjects.SetSize(m.layout.RightW, m.layout.RightH)
	m.content.SetSize(m.layout.RightW, m.layout.RightH)
}

// Focused returns the current focus (for the status bar/top hints).
func (m Model) Focused() Focus { return m.focus }

// Filtering indicates whether the filter is currently being edited (used
// at the top level to avoid intercepting global hotkeys like Tab
// while typing).
func (m Model) Filtering() bool {
	return m.streams.FilterState() == list.Filtering || m.subjects.FilterState() == list.Filtering
}

// HasActiveFilter indicates whether a filter exists in any state—either
// being typed or already applied. Used to ensure Esc isn't swallowed as a no-op
// in list mode, but instead reaches list.Model to reset the filter.
func (m Model) HasActiveFilter() bool {
	return m.streams.FilterState() != list.Unfiltered ||
		m.subjects.FilterState() != list.Unfiltered
}

// InContentMode is true if the right panel is currently showing the message
// view rather than the subjects list (needed for contextual hints).
func (m Model) InContentMode() bool { return m.mode == modeContent }

// SelectedStreamName returns the name of the stream currently selected in the list
// (if the list is not empty) — used for the create/delete modals at the top.
func (m Model) SelectedStreamName() (string, bool) {
	sel, ok := m.streams.SelectedItem().(streamItem)
	if !ok {
		return "", false
	}
	return sel.summary.Name, true
}

// SetGeneration tags later loads, so that results requested through a
// previous connection are ignored.
func (m *Model) SetGeneration(gen int) { m.gen = gen }

// Update model
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case streamsLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		items := make([]list.Item, len(msg.items))
		for i, s := range msg.items {
			items[i] = streamItem{summary: s}
		}
		m.streams.SetItems(items)
		return m, m.refreshSubjectsForSelection()

	case messagesLoadedMsg:
		m.loadingMessages = false
		if msg.err != nil {
			// Не передаем ошибку в модель, рендерим здесь.
			// m.err = msg.err
			errText := m.theme.Danger.Width(m.layout.RightW).Render("Error: " + msg.err.Error())
			body := errText + "\n\n"
			m.content.SetContent(msg.subject, subtitleForMessages(msg.stream, len(msg.items)), body)
			return m, nil
		}
		m.err = nil
		m.content.SetContent(msg.subject, subtitleForMessages(msg.stream, len(msg.items)), formatMessages(msg.items))
		return m, nil

	case streamInfoLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.content.SetContent(msg.name, "Stream Info · esc/h/← back · y copy", formatStreamInfo(m.theme, msg.info))
		return m, nil

	case streamConsumersLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.content.SetContent(msg.name, "Stream Consumers · esc/h/← back · y copy", formatConsumers(msg.consumerInfo, m.theme))
		return m, nil

	case tea.KeyMsg:
		if m.focus == FocusStreams && m.streams.FilterState() == list.Filtering {
			var cmd tea.Cmd
			m.streams, cmd = m.streams.Update(msg)
			return m, cmd
		}
		if m.focus == FocusSubjects && m.subjects.FilterState() == list.Filtering {
			var cmd tea.Cmd
			m.subjects, cmd = m.subjects.Update(msg)
			return m, cmd
		}
		if m.mode == modeContent {
			if msg.String() == "h" || msg.String() == "left" || msg.String() == "esc" {
				m.mode = modeList
				return m, nil
			}
			var cmd tea.Cmd
			m.content, cmd = m.content.Update(msg)
			return m, cmd
		}

		switch {
		case bkey.Matches(msg, m.keys.Select) || msg.String() == "l" || msg.String() == "right":
			if m.focus == FocusStreams {
				m.focus = FocusSubjects
				return m, nil
			}
			if m.focus == FocusSubjects {
				return m.enterContentMode()
			}
		case msg.String() == "h" || msg.String() == "left":
			if m.focus == FocusSubjects {
				m.focus = FocusStreams
				return m, nil
			}
		}
		// в последнюю очередь клавиши конкретной панели
		var (
			next    Model
			cmd     tea.Cmd
			handled bool
		)
		switch m.focus {
		case FocusStreams:
			next, cmd, handled = m.handleStreamsKey(msg)
		case FocusSubjects:
			next, cmd, handled = m.handleSubjectsKey(msg)
		}
		if handled {
			return next, cmd
		}

	}

	if m.mode == modeContent {
		var cmd tea.Cmd
		m.content, cmd = m.content.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	switch m.focus {
	case FocusStreams:
		prevSelected, _ := m.streams.SelectedItem().(streamItem)
		m.streams, cmd = m.streams.Update(msg)
		newSelected, ok := m.streams.SelectedItem().(streamItem)
		if !ok || prevSelected.summary.Name != newSelected.summary.Name {
			return m, tea.Batch(cmd, m.refreshSubjectsForSelection())
		}
	case FocusSubjects:
		m.subjects, cmd = m.subjects.Update(msg)
	}

	return m, cmd
}

// enterContentMode initiates the loading of messages for the selected subject
// and switches the right panel to view mode.
func (m Model) enterContentMode() (Model, tea.Cmd) {
	streamSel, ok := m.streams.SelectedItem().(streamItem)
	if !ok {
		return m, nil
	}
	subjSel, ok := m.subjects.SelectedItem().(subjectItem)
	if !ok {
		return m, nil
	}

	m.mode = modeContent
	m.loadingMessages = true
	m.content.SetContent(subjSel.subject, "loading...", "")

	return m, m.loadMessagesCmd(streamSel.summary.Name, subjSel.subject)
}

// enterStreamInfoMode initiates the loading of StreamInfo for the selected stream
// and switches the right panel to view mode.
func (m Model) enterStreamInfoMode() (Model, tea.Cmd) {
	streamSel, ok := m.streams.SelectedItem().(streamItem)
	if !ok {
		return m, nil
	}

	m.mode = modeContent
	m.content.SetContent(streamSel.summary.Name, "loading...", "")

	return m, m.loadStreamInfoCmd(streamSel.summary.Name)
}

// enterStreamInfoMode initiates the loading of StreamInfo for the selected stream
// and switches the right panel to view mode.
func (m Model) enterStreamConsumersMode() (Model, tea.Cmd) {
	streamSel, ok := m.streams.SelectedItem().(streamItem)
	if !ok {
		return m, nil
	}

	m.mode = modeContent
	m.content.SetContent(streamSel.summary.Name, "loading...", "")

	return m, m.loadStreamConsumersCmd(streamSel.summary.Name)
}

// refreshSubjectsForSelection updates the right-hand subjects panel
// based on the currently selected stream (without a network request — the subjects are already in StreamSummary).
func (m *Model) refreshSubjectsForSelection() tea.Cmd {
	m.mode = modeList

	sel, ok := m.streams.SelectedItem().(streamItem)
	if !ok {
		m.subjects.SetItems(nil)
		return nil
	}

	items := make([]list.Item, len(sel.summary.Subjects))
	for i, s := range sel.summary.Subjects {
		items[i] = subjectItem{subject: s}
	}
	m.subjects.SetItems(items)

	return func() tea.Msg { return SelectedStreamMsg{Name: sel.summary.Name} }
}

// View renders panels side-by-side (or a list plus a message view).
func (m Model) View() string {
	th := m.theme

	if m.err != nil {
		return th.Danger.Render(fmt.Sprintf("Error: %v", m.err))
	}

	leftStyle := th.PanelBorder
	rightStyle := th.PanelBorder
	if m.focus == FocusStreams && m.mode == modeList {
		leftStyle = th.PanelBorderOn
	} else {
		rightStyle = th.PanelBorderOn
	}

	right := m.subjects.View()
	if m.mode == modeContent {
		right = m.content.View()
	}
	return m.layout.Render(leftStyle, rightStyle, m.streams.View(), right)
}

func subtitleForMessages(stream string, count int) string {
	return fmt.Sprintf("stream=%s · %d msg · esc/h/← back · y copy", stream, count)
}

func formatMessages(msgs []natsclient.Message) string {
	if len(msgs) == 0 {
		return "(no msg for subject)"
	}

	var b strings.Builder
	for i, m := range msgs {
		if i > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "#%d  %s  %s  (%d bytes)\n",
			m.Sequence, m.Timestamp.Format(time.RFC3339), m.Subject, len(m.Data))
		b.WriteString(strings.Repeat("-", 40))
		b.WriteString("\n")
		// Format JSON
		data := format.PrettifyJSON(m.Data)
		b.Write(data)
	}
	return b.String()
}

func formatStreamInfo(th theme.Theme, info *jetstream.StreamInfo) string {
	if info == nil {
		return th.Muted.Render("(no data)")
	}
	cfg, st := info.Config, info.State

	var b strings.Builder
	b.WriteString(th.Section("Name / Subjects / Storage"))
	b.WriteString(th.Row("Name:", cfg.Name))
	b.WriteString(th.Row("Subjects:", strings.Join(cfg.Subjects, ", ")))
	b.WriteString(th.Row("Storage:", cfg.Storage.String()))
	b.WriteString(th.Row("Created:", info.Created.Format(time.RFC3339)))

	b.WriteString(th.Section("Options: ----"))
	b.WriteString(th.Row("Retention:", cfg.Retention.String()))
	b.WriteString(th.Row("Replicas:", fmt.Sprintf("%d", cfg.Replicas)))
	b.WriteString(th.BoolRow("Direct Get:", cfg.AllowDirect))
	b.WriteString(th.BoolRow("Allow TTL:", cfg.AllowMsgTTL))
	b.WriteString(th.BoolRow("Allow Schedule:", cfg.AllowMsgSchedules))
	b.WriteString(th.BoolRow("Allow Counters:", cfg.AllowMsgCounter))

	b.WriteString(th.Section("Limits: ----"))
	b.WriteString(th.Row("Max Age:", cfg.MaxAge.String()))
	b.WriteString(th.Row("Max Msgs:", fmt.Sprintf("%d", cfg.MaxMsgs)))
	b.WriteString(th.Row("Max Msgs Size:", format.BytesSigned(int64(cfg.MaxMsgSize))))
	b.WriteString(th.Row("Max Bytes:", format.BytesSigned(cfg.MaxBytes)))

	b.WriteString(th.Section("State:  ----"))
	b.WriteString(th.Row("Messages:", fmt.Sprintf("%d", st.Msgs)))
	b.WriteString(th.Row("Bytes:", format.Bytes(st.Bytes)))
	b.WriteString(th.Row("First Seq:", fmt.Sprintf("%d  (%s)", st.FirstSeq, st.FirstTime.Format(time.RFC3339))))
	b.WriteString(th.Row("Last Seq:", fmt.Sprintf("%d  (%s)", st.LastSeq, st.LastTime.Format(time.RFC3339))))
	b.WriteString(th.Row("Active Cons:", fmt.Sprintf("%d", st.Consumers)))

	return b.String()
}

func formatConsumers(items []natsclient.ConsumerInfo, th theme.Theme) string {
	if len(items) == 0 {
		return th.Muted.Render("No consumers found.")
	}

	lines := make([]string, 0, len(items)*2)
	for _, c := range items {
		nameStyle := th.EntryName
		if c.Delivered == 0 {
			nameStyle = th.EntryNameMuted
		}

		lines = append(lines, nameStyle.Render(fmt.Sprintf("• %s", c.Name)))

		lastStr := "-"
		if c.Last != nil {
			lastStr = c.Last.Format("2006-01-02 15:04:05")
		}
		filters := strings.Join(c.FilterSubjects, ", ")
		if filters == "" {
			filters = "-"
		}

		meta := fmt.Sprintf("filters: %s  pending: %d  delivered: %d  last: %s",
			filters, c.NumPending, c.Delivered, lastStr)
		lines = append(lines, th.EntryMeta.Render(meta))
	}

	return strings.Join(lines, "\n")
}

// Key binding
func (m Model) handleStreamsKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	switch {
	case bkey.Matches(msg, m.keys.Info):
		next, cmd := m.enterStreamInfoMode()
		return next, cmd, true
	case bkey.Matches(msg, m.keys.Consumers):
		next, cmd := m.enterStreamConsumersMode()
		return next, cmd, true
	}
	return m, nil, false
}

func (m Model) handleSubjectsKey(_ tea.KeyMsg) (Model, tea.Cmd, bool) {
	// пока своих клавиш нет, новые добавлять сюда
	return m, nil, false
}
