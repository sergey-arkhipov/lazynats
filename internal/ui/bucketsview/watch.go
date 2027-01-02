package bucketsview

import (
	"context"
	"fmt"
	"strings"

	"lazynats/internal/ui/format"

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
	m.watchRendered = nil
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

func formatEntry(e jetstream.KeyValueEntry) string {
	op := "PUT"
	switch e.Operation() {
	case jetstream.KeyValueDelete:
		op = "DEL"
	case jetstream.KeyValuePurge:
		op = "PURGE"
	}
	head := fmt.Sprintf("%s %-5s rev=%d %s",
		e.Created().Format("02.01 15:04:05"), op, e.Revision(), e.Key())

	if op != "PUT" || len(e.Value()) == 0 {
		return head
	}
	body := format.PrettifyJSON([]byte(ansi.Strip(string(e.Value()))))
	return head + "\n" + string(body) // без цветов, в таком виде и копируется
}

// renderItem готовит одно событие для экрана.
func (m Model) renderItem(item string) string {
	width := m.watchVP.Width
	head, body, hasBody := strings.Cut(item, "\n")
	head = ansi.Truncate(m.styleHead(head), width, "…")
	if !hasBody {
		return head
	}
	body = strings.NewReplacer("\r", "", "\t", "  ").Replace(body)
	body = format.HighlightMixedContent(
		format.StripEmojiSelector(body),
		m.theme.JSONPalette(),
	)
	return head + "\n" + format.HardWrap(body, width)
}

func (m *Model) addWatchLine(item string) {
	follow := m.watchVP.AtBottom()
	m.watchLines = append(m.watchLines, item)
	m.watchRendered = append(m.watchRendered, m.renderItem(item))
	if n := len(m.watchLines) - maxWatchLines; n > 0 {
		m.watchLines = m.watchLines[n:]
		m.watchRendered = m.watchRendered[n:]
	}
	m.watchVP.SetContent(strings.Join(m.watchRendered, "\n"))
	if follow {
		m.watchVP.GotoBottom()
	}
}

// renderWatch перерисовывает всё, нужен при изменении размера окна.
func (m *Model) renderWatch() {
	m.watchRendered = make([]string, len(m.watchLines))
	for i, item := range m.watchLines {
		m.watchRendered[i] = m.renderItem(item)
	}
	m.watchVP.SetContent(strings.Join(m.watchRendered, "\n"))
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

// styleHead раскрашивает заголовок "время OP rev=N ключ".
// Прочие строки (— live —, ошибки) возвращает как есть.
func (m Model) styleHead(head string) string {
	f := strings.Fields(head)
	if len(f) != 5 || !strings.HasPrefix(f[3], "rev=") {
		return head
	}
	when, op, rev, key := f[0]+" "+f[1], f[2], f[3], f[4]

	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("3")) // жёлтый из палитры терминала

	return when + " " +
		m.theme.Success.Render(fmt.Sprintf("%-5s", op)) + " " +
		keyStyle.Render(key) + "  " +
		rev
}
