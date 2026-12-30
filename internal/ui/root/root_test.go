package root

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/stretchr/testify/require"

	"lazynats/internal/config"
	"lazynats/internal/natsclient"
	"lazynats/internal/ui/connswitch"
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

func TestDeleteBucketThroughConfirm(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	err := client.CreateBucket(t.Context(), "del-me")
	require.NoError(t, err, "expected create bucket")

	m := New(client, theme.Default())
	m, _ = send(t, m, m.pages[1].Init()())
	m, _ = press(t, m, "tab")

	// "n" cancels, "y" deletes.
	for _, answer := range []string{"n", "y"} {
		var cmd tea.Cmd
		m, cmd = press(t, m, "d")
		if cmd == nil {
			t.Fatal("d must open the delete confirmation")
		}
		m, _ = send(t, m, cmd()) // modal.OpenMsg
		if m.dialog == nil || !strings.Contains(m.View(), "del-me") {
			t.Fatal("expected delete confirmation for del-me")
		}

		m, cmd = press(t, m, answer)
		m, cmd = send(t, m, cmd()) // modal.ConfirmResultMsg
		if m.dialog != nil {
			t.Fatal("dialog must be closed")
		}

		if answer == "n" {
			if cmd != nil {
				t.Fatal("cancel must not start an action")
			}
			if _, err := client.BucketStatus(t.Context(), "del-me"); err != nil {
				t.Fatalf("cancel must keep the bucket: %v", err)
			}
			continue
		}

		if cmd == nil {
			t.Fatal("confirm must start the deletion")
		}
		m, _ = send(t, m, cmd()) // результат удаления
	}
	if _, err := client.BucketStatus(t.Context(), "del-me"); err == nil {
		t.Error("bucket must be deleted")
	}
	if m.banner != `Bucket "del-me" deleted` {
		t.Errorf("banner = %q", m.banner)
	}
}

// "n" goes to the page, and the OpenMsg it returns opens the dialog.
func TestOpenAndResizeDialog(t *testing.T) {
	m := newTestModel(t)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = press(t, m, "tab") // Buckets
	m.banner = "old banner"

	m, cmd := press(t, m, "n")
	if cmd == nil {
		t.Fatal("expected a command that opens the dialog")
	}
	m, _ = send(t, m, cmd())

	if m.dialog == nil || !strings.Contains(m.View(), "New bucket") {
		t.Fatalf("expected the new bucket dialog:\n%s", m.View())
	}
	if m.banner != "" {
		t.Errorf("banner = %q, want empty", m.banner)
	}

	// The dialog fills the screen, so its view shows the size it was given.
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 30}, {Width: 120, Height: 40}} {
		m, _ = send(t, m, size)
		w, h := lipgloss.Width(m.View()), lipgloss.Height(m.View())
		if w != size.Width || h != size.Height {
			t.Errorf("dialog size = %dx%d, want %dx%d", w, h, size.Width, size.Height)
		}
	}
}

func TestBanner(t *testing.T) {
	tests := []struct {
		name   string
		msg    tab.ActionDoneMsg
		want   string
		danger bool
	}{
		{"success", tab.ActionDoneMsg{Success: "created"}, "created", false},
		{"error", tab.ActionDoneMsg{Success: "created", Err: errors.New("fail")}, "fail", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t)
			m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

			m, _ = send(t, m, tt.msg)

			if m.banner != tt.want || m.bannerDanger != tt.danger {
				t.Errorf("banner = %q, danger = %v", m.banner, m.bannerDanger)
			}
			if !strings.Contains(m.View(), tt.want) {
				t.Errorf("View() has no banner %q:\n%s", tt.want, m.View())
			}
		})
	}
}

func TestBannerClearedOnRefresh(t *testing.T) {
	m := newTestModel(t)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m, _ = send(t, m, tab.ActionDoneMsg{Err: errors.New("boom-banner")})

	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})

	if m.banner != "" {
		t.Errorf("banner = %q, want empty", m.banner)
	}
	if strings.Contains(m.View(), "boom-banner") {
		t.Errorf("View() still has banner:\n%s", m.View())
	}
}

func TestStaleConnectionResult(t *testing.T) {
	m := newTestModel(t)
	current := m.client

	// Adjust the signature to connswitch.DialFunc.
	dial := func(config.Connection) (*natsclient.Client, error) {
		return nil, errors.New("dial failed")
	}
	m = m.WithConnections(nil, current.ConnectedURL(), dial)

	m, first := send(t, m, connswitch.RequestMsg{Conn: config.Connection{Name: "first"}})
	m, _ = send(t, m, connswitch.RequestMsg{Conn: config.Connection{Name: "second"}})

	// The answer for "first" arrives after "second" was requested.
	m, cmd := send(t, m, first())

	if cmd != nil {
		t.Error("stale result must not start anything")
	}
	if m.client != current || m.gen != 0 {
		t.Error("stale result must not switch the client")
	}
	if m.bannerDanger || !strings.Contains(m.banner, "second") {
		t.Errorf("banner = %q, want the pending connection", m.banner)
	}
}
