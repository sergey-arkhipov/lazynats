package bucketsview

import (
	"context"
	"fmt"
	"strings"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	modeWatch     = modeContent + 1
	maxWatchLines = 500
)

type watchStartedMsg struct {
	gen, id int
	ch      <-chan jetstream.KeyValueEntry
	err     error
}

type watchEventMsg struct {
	gen, id int
	ch      <-chan jetstream.KeyValueEntry
	entry   jetstream.KeyValueEntry
	ok      bool
}

type watchCopiedMsg struct{ err error }

func (m Model) copyWatchCmd() tea.Cmd {
	// строка собирается сразу, новые события её уже не изменят
	text := ansi.Strip(strings.Join(m.watchLines, "\n"))
	return func() tea.Msg {
		return watchCopiedMsg{err: clipboard.WriteAll(text)}
	}
}

func (m Model) startWatch() (Model, tea.Cmd) {
	bucket, ok := m.SelectedBucketName()
	if !ok {
		return m, nil
	}
	m.StopWatch()

	ctx, cancel := context.WithCancel(context.Background()) // без таймаута!
	m.watchCancel = cancel
	m.watchID++
	m.watchBucket = bucket
	m.watchLines = nil
	m.watchNotice = ""
	m.watchVP.SetContent("")
	m.mode = modeWatch

	client, gen, id := m.client, m.gen, m.watchID
	return m, func() tea.Msg {
		ch, err := client.WatchBucket(ctx, bucket)
		return watchStartedMsg{gen: gen, id: id, ch: ch, err: err}
	}
}

func waitWatch(gen, id int, ch <-chan jetstream.KeyValueEntry) tea.Cmd {
	return func() tea.Msg {
		e, ok := <-ch
		return watchEventMsg{gen: gen, id: id, ch: ch, entry: e, ok: ok}
	}
}

// StopWatch безопасно вызывать повторно.
func (m *Model) StopWatch() {
	if m.watchCancel != nil {
		m.watchCancel()
		m.watchCancel = nil
	}
}

func (m *Model) addWatchLine(line string) {
	follow := m.watchVP.AtBottom() // не дёргаем экран, если пролистали вверх
	m.watchLines = append(m.watchLines, line)
	if len(m.watchLines) > maxWatchLines {
		m.watchLines = m.watchLines[len(m.watchLines)-maxWatchLines:]
	}
	m.renderWatch()
	if follow {
		m.watchVP.GotoBottom()
	}
}

func (m *Model) renderWatch() {
	out := make([]string, len(m.watchLines))
	for i, l := range m.watchLines {
		// на экране: одно событие в одну строку, с обрезкой
		l = strings.NewReplacer("\r", "", "\n", " ", "\t", " ").Replace(l)
		out[i] = ansi.Truncate(l, m.watchVP.Width, "…")
	}
	m.watchVP.SetContent(strings.Join(out, "\n"))
}

func formatEntry(e jetstream.KeyValueEntry) string {
	op, val := "PUT", ansi.Strip(string(e.Value())) // значение без обрезки
	switch e.Operation() {
	case jetstream.KeyValueDelete:
		op, val = "DEL", ""
	case jetstream.KeyValuePurge:
		op, val = "PURGE", ""
	}
	return fmt.Sprintf("%s %-5s rev=%d %s %s",
		e.Created().Format("15:04:05"), op, e.Revision(), e.Key(), val)
}

func (m Model) watchView() string {
	wrapStyle := func(style lipgloss.Style, text string) string {
		return style.Render(text)
	}
	th := m.theme

	title := m.theme.Title.Render("Watch: " + m.watchBucket)
	help := "esc — back · j/k — move · y — copy"
	if m.watchNotice != "" {
		help = help + " · " + wrapStyle(th.Success, m.watchNotice)
	}
	help = m.theme.Muted.Render(ansi.Truncate(help, m.watchVP.Width, "…"))
	return title + "\n" + help + "\n" + m.watchVP.View()
}
