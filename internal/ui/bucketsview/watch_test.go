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
	m.watchBucket = "test-bucket"
	m.watchNotice = "copied"
	m.addWatchLine("— live —")

	got := ansi.Strip(m.watchView())
	for _, want := range []string{"Watch: test-bucket", "y — copy", "copied", "— live —"} {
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
	it.summary.Name = "test-bucket"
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

func TestWatch_EndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client := natsclient.NewNatsClient(t)

	require.NoError(t, client.CreateBucket(ctx, "test-bucket"), "cannot create bucket")
	put := func(k string) {
		require.NoError(t, client.CreateKeyValue(ctx, "test-bucket", k, "1"), "cannot put %q", k)
	}
	put("old")

	m, cmd := newSelectedModel(client).Update(key("w"))
	t.Cleanup(m.StopWatch)
	require.Equal(t, modeWatch, m.mode, "mode mismatch")
	require.Equal(t, "test-bucket", m.watchBucket, "bucket mismatch")

	step := func() {
		t.Helper()
		m, cmd = m.Update(run(t, cmd))
	}

	step() // watchStartedMsg
	step() // snapshot: old
	step() // snapshot end
	put("new")
	step()

	got := ansi.Strip(strings.Join(m.watchLines, "\n"))
	old, live, fresh := strings.Index(got, "old"), strings.Index(got, "— live —"), strings.Index(got, "new")
	require.GreaterOrEqual(t, old, 0, "old line missing:\n%s", got)
	require.GreaterOrEqual(t, live, old, "live marker before old:\n%s", got)
	require.GreaterOrEqual(t, fresh, live, "new line before live:\n%s", got)

	pending := cmd
	m, _ = m.Update(key("esc"))
	require.Equal(t, modeList, m.mode, "esc should stop watch")
	require.Nil(t, m.watchCancel, "watchCancel should be cleared")

	lines := len(m.watchLines)
	msg := run(t, pending)
	m, next := m.Update(msg)
	assert.Nil(t, next, "message after exit should be ignored")
	assert.Len(t, m.watchLines, lines, "lines should not change after exit")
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
			assert.Nil(t, cmd, "no command expected")
			require.Len(t, m.watchLines, 1, "expected a single watch line")
			assert.Contains(t, m.watchLines[0], tt.want, "watch line mismatch")
		})
	}
}

func TestUpdate_CopyNotice(t *testing.T) {
	m, _ := watchingModel().Update(watchCopiedMsg{})
	assert.Equal(t, "copied! ", m.watchNotice, "notice after copy")

	m, _ = m.Update(watchCopiedMsg{err: errors.New("no xclip")})
	assert.Equal(t, "copy error: no xclip", m.watchNotice, "notice after copy error")
}

func TestCopyWatchCmd(t *testing.T) {
	m := Model{watchLines: []string{"a", "\x1b[31mb\x1b[0m"}}
	cmd := m.copyWatchCmd()
	m.watchLines[0] = "changed"

	msg, ok := cmd().(watchCopiedMsg)
	require.True(t, ok, "expected watchCopiedMsg, got %T", cmd())
	if msg.err != nil {
		t.Skipf("clipboard unavailable: %v", msg.err)
	}

	got, err := clipboard.ReadAll()
	require.NoError(t, err, "clipboard read failed")
	assert.Equal(t, "a\nb", got, "clipboard content mismatch")
}

func TestStartWatch_NoSelection(t *testing.T) {
	m := New(nil, theme.Theme{})
	got, cmd := m.startWatch()
	assert.Nil(t, cmd, "watch should not start without a selected bucket")
	assert.Equal(t, modeList, got.mode, "mode mismatch")
	assert.Zero(t, got.watchID, "watchID should be zero")
	assert.Nil(t, got.watchCancel, "watchCancel should be nil")
}
