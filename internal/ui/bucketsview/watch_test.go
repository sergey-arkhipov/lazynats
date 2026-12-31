package bucketsview

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/theme"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type watchEntry struct {
	jetstream.KeyValueEntry
	key, value string
	op         jetstream.KeyValueOp
	rev        uint64
}

func (e watchEntry) Key() string                     { return e.key }
func (e watchEntry) Value() []byte                   { return []byte(e.value) }
func (e watchEntry) Operation() jetstream.KeyValueOp { return e.op }
func (e watchEntry) Revision() uint64                { return e.rev }
func (e watchEntry) Created() time.Time {
	return time.Date(2026, 3, 5, 7, 8, 9, 0, time.UTC)
}

func newWatchModel(width, height int) Model {
	return Model{watchVP: viewport.New(width, height)}
}

// squash убирает цвета и пробелы, чтобы не зависеть от деталей форматирования.
func squash(s string) string {
	return strings.Join(strings.Fields(ansi.Strip(s)), "")
}

func TestFormatEntry(t *testing.T) {
	tests := []struct {
		name string
		e    watchEntry
		want string
	}{
		{
			"put без значения",
			watchEntry{key: "a", op: jetstream.KeyValuePut, rev: 1},
			"05.03 07:08:09 PUT   rev=1 a",
		},
		{
			"delete",
			watchEntry{key: "a", value: "x", op: jetstream.KeyValueDelete, rev: 2},
			"05.03 07:08:09 DEL   rev=2 a",
		},
		{
			"purge",
			watchEntry{key: "a", value: "x", op: jetstream.KeyValuePurge, rev: 3},
			"05.03 07:08:09 PURGE rev=3 a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatEntry(tt.e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFormatEntry_Body(t *testing.T) {
	got := formatEntry(watchEntry{
		key: "a", value: "\x1b[31m{\"n\":1}\x1b[0m", op: jetstream.KeyValuePut, rev: 4,
	})

	head, body, ok := strings.Cut(got, "\n")
	require.True(t, ok, "expected newline in entry: %q", got)
	assert.Equal(t, "05.03 07:08:09 PUT   rev=4 a", head, "header mismatch")
	assert.NotContains(t, body, "\x1b", "body still contains ANSI codes")
	assert.Equal(t, `{"n":1}`, squash(body), "body mismatch")
}

func TestStyleHead(t *testing.T) {
	m := newWatchModel(80, 10)

	got := ansi.Strip(m.styleHead("05.03 07:08:09 PUT rev=7 my.key"))
	assert.Equal(t, "05.03 07:08:09 PUT   my.key  rev=7", got, "formatted header mismatch")

	for _, s := range []string{"", "— live —", "a b c d e", "one two three rev=1"} {
		assert.Equal(t, s, m.styleHead(s), "styleHead(%q) should return input unchanged", s)
	}
}

func TestRenderItem(t *testing.T) {
	const width = 20
	m := newWatchModel(width, 10)
	item := "05.03 07:08:09 PUT   rev=1 " + strings.Repeat("k", 50) +
		"\n\t" + strings.Repeat("v", 50) + "\r"

	got := m.renderItem(item)
	assert.NotContains(t, got, "\t", "tab remained in rendered item")
	assert.NotContains(t, got, "\r", "carriage return remained in rendered item")

	lines := strings.Split(got, "\n")
	require.NotEmpty(t, lines, "expected at least one line")
	assert.True(t, strings.HasSuffix(ansi.Strip(lines[0]), "…"),
		"header not truncated: %q", lines[0])

	for i, l := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(l), width,
			"line %d width exceeds %d: %q", i, width, l)
	}

	require.Greater(t, len(lines), 1, "expected wrapped body line")
	body := squash(strings.Join(lines[1:], ""))
	assert.Equal(t, 50, strings.Count(body, "v"), "body text lost during wrap")
}

func TestAddWatchLine_Limit(t *testing.T) {
	m := newWatchModel(80, 5)
	for i := range maxWatchLines + 3 {
		m.addWatchLine(fmt.Sprintf("line-%d", i))
	}

	require.Len(t, m.watchLines, maxWatchLines, "watchLines length")
	require.Len(t, m.watchRendered, maxWatchLines, "watchRendered length")

	assert.Equal(t, "line-3", m.watchLines[0], "first retained line")
	assert.Equal(t, fmt.Sprintf("line-%d", maxWatchLines+2), m.watchLines[maxWatchLines-1], "last retained line")
}

func TestAddWatchLine_Follow(t *testing.T) {
	m := newWatchModel(80, 3)
	for i := range 10 {
		m.addWatchLine(fmt.Sprintf("line-%d", i))
	}
	require.True(t, m.watchVP.AtBottom(), "should follow new lines")

	m.watchVP.SetYOffset(2)
	m.addWatchLine("new")
	assert.Equal(t, 2, m.watchVP.YOffset, "scroll offset should not change")
}

func TestRenderWatch_Resize(t *testing.T) {
	m := newWatchModel(80, 10)
	m.addWatchLine("05.03 07:08:09 PUT   rev=1 " + strings.Repeat("k", 40))
	before := m.watchRendered[0]

	m.watchVP.Width = 20
	m.renderWatch()

	assert.NotEqual(t, before, m.watchRendered[0], "should re-render for new width")
	assert.LessOrEqual(t, ansi.StringWidth(m.watchRendered[0]), 20, "rendered line too wide")
	assert.True(t, strings.HasSuffix(m.watchLines[0], strings.Repeat("k", 40)),
		"source line should not change")
}

func TestWatchView(t *testing.T) {
	m := newWatchModel(80, 5)
	m.watchBucket = "cfg"
	m.watchNotice = "copied"
	m.addWatchLine("— live —")

	got := ansi.Strip(m.watchView())
	for _, want := range []string{"Watch: cfg", "y — copy", "copied", "— live —"} {
		assert.Contains(t, got, want, "missing %q in watch view", want)
	}
}

func TestWaitWatch(t *testing.T) {
	ch := make(chan jetstream.KeyValueEntry, 2)
	ch <- watchEntry{key: "a"}
	ch <- nil // конец снимка
	close(ch)

	next := func() watchEventMsg { return waitWatch(1, 2, ch)().(watchEventMsg) }

	msg := next()
	require.True(t, msg.ok, "expected ok event")
	assert.Equal(t, 1, msg.gen, "generation mismatch")
	assert.Equal(t, 2, msg.id, "id mismatch")
	assert.Equal(t, "a", msg.entry.Key(), "key mismatch")

	msg = next()
	require.True(t, msg.ok, "expected ok snapshot end")
	assert.Nil(t, msg.entry, "expected nil entry at snapshot end")

	msg = next()
	assert.False(t, msg.ok, "expected not-ok on closed channel")
}

func TestStopWatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := Model{watchCancel: cancel}

	m.StopWatch()
	m.StopWatch() // повторный вызов безопасен

	assert.Error(t, ctx.Err(), "watch should be stopped")
	assert.Nil(t, m.watchCancel, "watchCancel should be cleared")
}

// Model tests

func key(s string) tea.KeyMsg {
	if s == "esc" {
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func newSelectedModel(client *natsclient.Client) Model {
	m := New(client, theme.Theme{})
	var it bucketItem
	it.summary.Name = "cfg"
	m.buckets.SetItems([]list.Item{it})
	m.watchVP.Width, m.watchVP.Height = 80, 20
	return m
}

// run выполняет команду с таймаутом, чтобы тест не завис.
func run(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("ожидалась команда, получен nil")
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("команда не завершилась")
		return nil
	}
}

func startViewServer(t *testing.T) string {
	t.Helper()
	srv, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: -1, JetStream: true, StoreDir: t.TempDir(),
		NoLog: true, NoSigs: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	go srv.Start()
	t.Cleanup(func() { srv.Shutdown(); srv.WaitForShutdown() })
	if !srv.ReadyForConnections(5 * time.Second) {
		t.Fatal("сервер не запустился")
	}
	return srv.ClientURL()
}

func TestWatch_EndToEnd(t *testing.T) {
	url := startViewServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	kv, err := js.CreateKeyValue(ctx, jetstream.KeyValueConfig{Bucket: "cfg"})
	if err != nil {
		t.Fatal(err)
	}
	put := func(k string) {
		if _, err := kv.PutString(ctx, k, "1"); err != nil {
			t.Fatal(err)
		}
	}
	put("old")

	client, err := natsclient.Connect(ctx, natsclient.Options{URL: url})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	m, cmd := newSelectedModel(client).Update(key("w"))
	t.Cleanup(m.StopWatch)
	if m.mode != modeWatch || m.watchBucket != "cfg" {
		t.Fatalf("mode = %v, bucket = %q", m.mode, m.watchBucket)
	}
	step := func() {
		t.Helper()
		m, cmd = m.Update(run(t, cmd))
	}

	step() // watchStartedMsg
	step() // снимок: old
	step() // конец снимка
	put("new")
	step()

	got := ansi.Strip(strings.Join(m.watchLines, "\n"))
	old, live, fresh := strings.Index(got, "old"), strings.Index(got, "— live —"), strings.Index(got, "new")
	if old < 0 || live < old || fresh < live {
		t.Errorf("неверный порядок строк:\n%s", got)
	}

	pending := cmd // ожидание следующего события
	m, _ = m.Update(key("esc"))
	if m.mode != modeList || m.watchCancel != nil {
		t.Fatal("esc должен остановить watch")
	}
	lines := len(m.watchLines)
	msg := run(t, pending) // канал закрылся после отмены
	m, next := m.Update(msg)
	if next != nil || len(m.watchLines) != lines {
		t.Error("сообщение после выхода должно игнорироваться")
	}
}

func watchingModel() Model {
	m := newSelectedModel(nil)
	m.mode, m.gen, m.watchID = modeWatch, 1, 2
	return m
}

func TestUpdate_StaleWatchMsgs(t *testing.T) {
	tests := map[string]struct {
		gen, id int
		leave   bool
	}{
		"старое соединение": {gen: 0, id: 2},
		"старый watch":      {gen: 1, id: 1},
		"вышли из watch":    {gen: 1, id: 2, leave: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			m := watchingModel()
			if tt.leave {
				m.mode = modeList
			}
			for _, msg := range []tea.Msg{
				watchStartedMsg{gen: tt.gen, id: tt.id, err: errors.New("boom")},
				watchEventMsg{gen: tt.gen, id: tt.id, ok: true},
			} {
				got, cmd := m.Update(msg)
				if cmd != nil || len(got.watchLines) != 0 {
					t.Errorf("%T не проигнорирован", msg)
				}
			}
		})
	}
}

func TestUpdate_WatchFailures(t *testing.T) {
	tests := map[string]struct {
		msg  tea.Msg
		want string
	}{
		"ошибка старта": {watchStartedMsg{gen: 1, id: 2, err: errors.New("boom")}, "boom"},
		"канал закрыт":  {watchEventMsg{gen: 1, id: 2}, "— watch closed —"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			m, cmd := watchingModel().Update(tt.msg)
			if cmd != nil {
				t.Error("ждать больше нечего")
			}
			if len(m.watchLines) != 1 || !strings.Contains(m.watchLines[0], tt.want) {
				t.Errorf("строки: %q", m.watchLines)
			}
		})
	}
}

func TestUpdate_CopyNotice(t *testing.T) {
	m, _ := watchingModel().Update(watchCopiedMsg{})
	if m.watchNotice != "copied! " {
		t.Errorf("notice = %q", m.watchNotice)
	}
	m, _ = m.Update(watchCopiedMsg{err: errors.New("no xclip")})
	if m.watchNotice != "copy error: no xclip" {
		t.Errorf("notice = %q", m.watchNotice)
	}
}

func TestCopyWatchCmd(t *testing.T) {
	m := Model{watchLines: []string{"a", "\x1b[31mb\x1b[0m"}}
	cmd := m.copyWatchCmd()
	m.watchLines[0] = "changed"

	if msg := cmd().(watchCopiedMsg); msg.err != nil {
		t.Skipf("буфер обмена недоступен: %v", msg.err)
	}
	got, err := clipboard.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if got != "a\nb" {
		t.Errorf("в буфере %q", got)
	}
}

func TestStartWatch_NoSelection(t *testing.T) {
	m := New(nil, theme.Theme{})
	got, cmd := m.startWatch()
	if cmd != nil || got.mode != modeList || got.watchID != 0 || got.watchCancel != nil {
		t.Error("без выбранного бакета watch не должен стартовать")
	}
}
