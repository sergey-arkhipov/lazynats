package bucketsview

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/theme"
)

var errBoom = errors.New("boom")

// errorCases — все сообщения, способные принести ошибку загрузки.
var errorCases = []struct {
	name string
	msg  func(gen int, err error) tea.Msg
}{
	{"buckets", func(gen int, err error) tea.Msg {
		return bucketsLoadedMsg{gen: gen, err: err}
	}},
	{"keys", func(gen int, err error) tea.Msg {
		return keysLoadedMsg{gen: gen, bucket: "a", err: err}
	}},
	{"value", func(gen int, err error) tea.Msg {
		return valueLoadedMsg{gen: gen, bucket: "a", key: "k1", err: err}
	}},
	{"status", func(gen int, err error) tea.Msg {
		return bucketStatusLoadedMsg{gen: gen, bucket: "a", err: err}
	}},
}

// newLoadedModel возвращает модель с бакетами a, b и ключом k1.
// Клиент не нужен: возвращаемые команды в тестах не выполняются.
func newLoadedModel(t *testing.T) Model {
	t.Helper()

	m := New(nil, theme.Theme{})
	m, _ = m.Update(bucketsLoadedMsg{items: []natsclient.BucketSummary{
		{Name: "a"}, {Name: "b"},
	}})
	m, _ = m.Update(keysLoadedMsg{bucket: "a", items: []string{"k1"}})

	if m.err != nil {
		t.Fatalf("unexpected setup error: %v", m.err)
	}
	return m
}

func TestLoadErrorIsShown(t *testing.T) {
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			m := newLoadedModel(t)

			m, cmd := m.Update(tc.msg(m.gen, errBoom))

			if !errors.Is(m.err, errBoom) {
				t.Fatalf("err = %v, want %v", m.err, errBoom)
			}
			if cmd != nil {
				t.Error("expected no follow-up command")
			}
			if view := m.View(); !strings.Contains(view, "Error: boom") {
				t.Errorf("view does not show the error: %q", view)
			}
		})
	}
}

func TestLoadErrorKeepsPreviousData(t *testing.T) {
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			m := newLoadedModel(t)

			m, _ = m.Update(tc.msg(m.gen, errBoom))

			if got := len(m.buckets.Items()); got != 2 {
				t.Errorf("buckets = %d, want 2", got)
			}
			if got := len(m.keysL.Items()); got != 1 {
				t.Errorf("keys = %d, want 1", got)
			}
		})
	}
}

func TestErrorFromOldConnectionIsIgnored(t *testing.T) {
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			m := newLoadedModel(t)
			oldGen := m.gen
			m.SetGeneration(oldGen + 1)

			m, cmd := m.Update(tc.msg(oldGen, errBoom))

			if m.err != nil {
				t.Errorf("stale error was applied: %v", m.err)
			}
			if cmd != nil {
				t.Error("expected no command for a stale message")
			}
		})
	}
}

func TestSuccessfulLoadClearsError(t *testing.T) {
	successes := map[string]tea.Msg{
		"buckets": bucketsLoadedMsg{items: []natsclient.BucketSummary{{Name: "a"}}},
		"keys":    keysLoadedMsg{bucket: "a", items: []string{"k1"}},
		"value":   valueLoadedMsg{bucket: "a", key: "k1", entry: entrySnapshot{value: []byte("v")}},
		"status":  bucketStatusLoadedMsg{bucket: "a"},
	}

	for name, msg := range successes {
		t.Run(name, func(t *testing.T) {
			m := newLoadedModel(t)
			m.err = errBoom

			m, _ = m.Update(msg)

			if m.err != nil {
				t.Errorf("err = %v, want nil", m.err)
			}
		})
	}
}

// Ответ по бакету, который уже не выбран, не должен влиять на экран.
// С текущим кодом этот тест падает: err проверяется раньше имени бакета.
func TestKeysErrorForUnselectedBucketIsIgnored(t *testing.T) {
	m := newLoadedModel(t) // выбран "a"

	m, _ = m.Update(keysLoadedMsg{gen: m.gen, bucket: "b", err: errBoom})

	if m.err != nil {
		t.Errorf("error for unselected bucket was applied: %v", m.err)
	}
}

// Успешный ответ от старого соединения тоже не должен ничего менять:
// ни подменять списки, ни сбрасывать текущую ошибку.
func TestSuccessFromOldConnectionIsIgnored(t *testing.T) {
	cases := map[string]func(gen int) tea.Msg{
		"buckets": func(gen int) tea.Msg {
			return bucketsLoadedMsg{gen: gen, items: []natsclient.BucketSummary{{Name: "old"}}}
		},
		"keys": func(gen int) tea.Msg {
			return keysLoadedMsg{gen: gen, bucket: "a", items: []string{"old1", "old2"}}
		},
		"value": func(gen int) tea.Msg {
			return valueLoadedMsg{gen: gen, bucket: "a", key: "k1"}
		},
		"status": func(gen int) tea.Msg {
			return bucketStatusLoadedMsg{gen: gen, bucket: "a"}
		},
	}

	for name, msg := range cases {
		t.Run(name, func(t *testing.T) {
			m := newLoadedModel(t)
			oldGen := m.gen
			m.SetGeneration(oldGen + 1)
			m.err = errBoom

			m, cmd := m.Update(msg(oldGen))

			if !errors.Is(m.err, errBoom) {
				t.Errorf("stale response changed err: %v", m.err)
			}
			if cmd != nil {
				t.Error("expected no command for a stale message")
			}
			if got := len(m.buckets.Items()); got != 2 {
				t.Errorf("buckets = %d, want 2", got)
			}
			if got := len(m.keysL.Items()); got != 1 {
				t.Errorf("keys = %d, want 1", got)
			}
		})
	}
}

// Без выбранного бакета или ключа режим просмотра не открывается.
func TestEnterWithoutSelectionDoesNothing(t *testing.T) {
	noBuckets := func(t *testing.T) Model {
		return New(nil, theme.Theme{})
	}
	noKeys := func(t *testing.T) Model {
		m := newLoadedModel(t)
		m.keysL.SetItems(nil)
		return m
	}

	cases := []struct {
		name  string
		setup func(t *testing.T) Model
		enter func(m Model) (Model, tea.Cmd)
	}{
		{"content without bucket", noBuckets, Model.enterContentMode},
		{"content without key", noKeys, Model.enterContentMode},
		{"info without bucket", noBuckets, Model.enterBucketInfoMode},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, cmd := tc.enter(tc.setup(t))

			if got.InContentMode() {
				t.Error("content mode must not be opened")
			}
			if cmd != nil {
				t.Error("expected no command")
			}
		})
	}
}
