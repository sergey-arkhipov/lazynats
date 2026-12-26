package root

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nats-io/nats-server/v2/server"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/tab"
	"lazynats/internal/ui/theme"
)

// ---------------------------------------------------------------------
// Embedded NATS helper
// ---------------------------------------------------------------------

func startJetStreamServer(t *testing.T) string {
	t.Helper()
	opts := &server.Options{
		Host:      "127.0.0.1",
		Port:      -1,
		JetStream: true,
		StoreDir:  t.TempDir(),
		NoLog:     true,
		NoSigs:    true,
	}
	srv, err := server.NewServer(opts)
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	srv.Start()
	t.Cleanup(srv.Shutdown)
	if !srv.ReadyForConnections(5 * time.Second) {
		t.Fatal("server not ready")
	}
	return srv.ClientURL()
}

func newTestClient(t *testing.T, url string) *natsclient.Client {
	t.Helper()
	opt := natsclient.Options{URL: url}
	c, err := natsclient.Connect(t.Context(), opt)
	if err != nil {
		t.Fatalf("natsclient.New(%q): %v", url, err)
	}
	return c
}

func newTestModel(t *testing.T) Model {
	url := startJetStreamServer(t)
	client := newTestClient(t, url)
	return New(client, theme.Default())
}

// ---------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------

// press sends one key. Named keys: enter, esc, tab, shift+tab.
func press(t *testing.T, m Model, key string) (Model, tea.Cmd) {
	t.Helper()
	named := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	if k, ok := named[key]; ok {
		msg = tea.KeyMsg{Type: k}
	}
	return send(t, m, msg)
}

func send(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func TestTabs(t *testing.T) {
	m := newTestModel(t)
	m.banner = "some error"
	m, _ = press(t, m, "tab")
	if m.active != 1 || m.banner != "" {
		t.Errorf("after tab: active = %d, banner = %q", m.active, m.banner)
	}
	m, _ = press(t, m, "shift+tab")
	if m.active != 0 {
		t.Errorf("after shift+tab: active = %d", m.active)
	}
	if out := m.View(); !strings.Contains(out, "Streams") || !strings.Contains(out, "Buckets") {
		t.Errorf("View() missing tabs:\n%s", out)
	}
}

func TestQuitAndEsc(t *testing.T) {
	m := newTestModel(t)
	if _, cmd := press(t, m, "esc"); cmd != nil {
		t.Error("esc in list mode must not quit")
	}
	_, cmd := press(t, m, "q")
	if cmd == nil {
		t.Fatal("expected quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("q must quit")
	}
}

func TestDialogLifecycle(t *testing.T) {
	m := newTestModel(t)
	m, _ = press(t, m, "d")
	if m.dialog != nil {
		t.Fatal("nothing selected: no delete dialog expected")
	}

	m, _ = press(t, m, "n")
	if m.dialog == nil || !strings.Contains(m.View(), "New stream") {
		t.Fatal("expected the new stream form")
	}

	// Validation error keeps the form open.
	m, _ = press(t, m, "enter") // to the second field
	m, cmd := press(t, m, "enter")
	m, _ = send(t, m, cmd())
	if !strings.Contains(m.View(), "Stream name cannot be empty") {
		t.Errorf("expected validation error:\n%s", m.View())
	}

	m, cmd = press(t, m, "esc")
	m, _ = send(t, m, cmd())
	if m.dialog != nil {
		t.Error("esc must close the dialog")
	}
}

func TestCreateBucketThroughForm(t *testing.T) {
	m := newTestModel(t)
	m, _ = press(t, m, "tab")
	m, _ = press(t, m, "n")
	m, _ = press(t, m, "cfg")
	m, cmd := press(t, m, "enter")
	m, cmd = send(t, m, cmd()) // form answer
	if m.dialog != nil || cmd == nil {
		t.Fatal("expected closed dialog and a create command")
	}
	done, ok := cmd().(tab.ActionDoneMsg)
	if !ok || done.Err != nil {
		t.Fatalf("unexpected result: %#v", done)
	}
	m, _ = send(t, m, done)
	if m.banner != `Bucket "cfg" created` || m.bannerDanger {
		t.Errorf("banner = %q, danger = %v", m.banner, m.bannerDanger)
	}
}

func TestActionError(t *testing.T) {
	m := newTestModel(t)
	m, _ = send(t, m, tab.ActionDoneMsg{Err: errors.New("fail")})
	if m.banner != "fail" || !m.bannerDanger {
		t.Errorf("banner = %q, danger = %v", m.banner, m.bannerDanger)
	}
}

func TestDeleteBucketThroughConfirm(t *testing.T) {
	url := startJetStreamServer(t)
	prepareKVBucket(t, url, "del-me")
	client := newTestClient(t, url)
	m := New(client, theme.Default())
	m, _ = send(t, m, m.pages[1].Init()())
	m, _ = press(t, m, "tab")

	// "n" cancels, "y" deletes.
	for _, answer := range []string{"n", "y"} {
		m, _ = press(t, m, "d")
		if m.dialog == nil || !strings.Contains(m.View(), "del-me") {
			t.Fatal("expected delete confirmation for del-me")
		}
		var cmd tea.Cmd
		m, cmd = press(t, m, answer)
		m, cmd = send(t, m, cmd())
		if m.dialog != nil {
			t.Fatal("dialog must be closed")
		}
		if answer == "n" {
			if _, err := client.BucketStatus(t.Context(), "del-me"); err != nil {
				t.Fatalf("cancel must keep the bucket: %v", err)
			}
			continue
		}
		m, _ = send(t, m, cmd())
	}
	if _, err := client.BucketStatus(t.Context(), "del-me"); err == nil {
		t.Error("bucket must be deleted")
	}
	if m.banner != `Bucket "del-me" deleted` {
		t.Errorf("banner = %q", m.banner)
	}
}
