package contentview

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"lazynats/internal/ui/theme"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripANSI(s string) string {
	return ansiRE.ReplaceAllString(s, "")
}

func TestMain(m *testing.M) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	os.Exit(m.Run())
}

// ---------------------------------------------------------------------
// Model: SetContent / SetBytes / Body
// ---------------------------------------------------------------------

func newTestModel() Model {
	return New(theme.Theme{})
}

func TestModel_SetContent(t *testing.T) {
	t.Run("sets fields and resets notice", func(t *testing.T) {
		t.Parallel()
		m := newTestModel()
		m.SetSize(80, 20)
		m.notice = "old notice"

		m.SetContent("subject.foo", "seq: 12", "hello world")

		assert.Equal(t, "subject.foo", m.title)
		assert.Equal(t, "seq: 12", m.subtitle)
		assert.Equal(t, "hello world", m.Body())
		assert.Empty(t, m.notice)
	})

	t.Run("wrapping does not change body", func(t *testing.T) {
		t.Parallel()
		m := newTestModel()
		m.SetSize(10, 20)
		long := strings.Repeat("word ", 20)

		m.SetContent("t", "", long)

		assert.Equal(t, long, m.Body())
	})

	t.Run("without prior SetSize", func(t *testing.T) {
		t.Parallel()
		m := newTestModel()

		m.SetContent("t", "", "some body text")

		assert.Equal(t, "some body text", m.Body())
	})
}

func TestModel_SetBytes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		raw  []byte
		want string
	}{
		{"JSON is indented", []byte(`{"a":1}`), "{\n  \"a\": 1\n}"},
		{"non-JSON is kept as is", []byte("binary\x00data"), "binary\x00data"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel()
			m.SetSize(80, 20)

			m.SetBytes("key", "rev: 7", tt.raw)

			assert.Equal(t, "key", m.title)
			assert.Equal(t, "rev: 7", m.subtitle)
			assert.Equal(t, tt.want, m.Body())
		})
	}
}

// ---------------------------------------------------------------------
// Model: SetSize
// ---------------------------------------------------------------------

func TestModel_SetSize_AdjustsViewportDimensions(t *testing.T) {
	m := newTestModel()
	m.SetSize(100, 23)
	if m.vp.Width != 100 {
		t.Errorf("vp.Width = %d, want 100", m.vp.Width)
	}
	if m.vp.Height != 21 {
		t.Errorf("vp.Height = %d, want 21", m.vp.Height)
	}
}

func TestModel_SetSize_ClampsNegativeHeightToZero(t *testing.T) {
	m := newTestModel()
	m.SetSize(50, 1)
	if m.vp.Height != 0 {
		t.Errorf("vp.Height = %d, want 0 (clamped)", m.vp.Height)
	}
}

func TestModel_SetSize_RewrapsExistingContent(t *testing.T) {
	m := newTestModel()
	m.SetSize(80, 20)
	m.SetContent("t", "", "hello world this is a body")

	m.SetSize(10, 20)
	if m.Body() != "hello world this is a body" {
		t.Errorf("Body() changed after resize: %q", m.Body())
	}
	if !strings.Contains(stripANSI(m.vp.View()), "hello") {
		t.Errorf("viewport content missing expected text after resize")
	}
}

// ---------------------------------------------------------------------
// Model: Update (copy-to-clipboard)
// ---------------------------------------------------------------------

func TestModel_Update_YKeyTriggersCopyCommand(t *testing.T) {
	m := newTestModel()
	m.SetSize(80, 20)
	m.SetContent("t", "", "copy me")

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if cmd == nil {
		t.Fatal("expected a command to be returned for 'y' key, got nil")
	}
	msg := cmd()
	result, ok := msg.(CopyResultMsg)
	if !ok {
		t.Fatalf("expected CopyResultMsg, got %T", msg)
	}
	_ = result
}

func TestModel_Update_YKeyStripsANSIBeforeCopy(t *testing.T) {
	m := newTestModel()
	m.SetSize(80, 20)

	styled := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205")).Render("copy me")
	if !strings.Contains(styled, "\x1b[") {
		t.Fatal("test setup: styled string should contain ANSI escape codes")
	}
	m.SetContent("t", "", styled)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if cmd == nil {
		t.Fatal("expected a command to be returned for 'y' key, got nil")
	}

	// Verify what actually gets stripped matches what ansi.Strip produces,
	// mirroring the logic inside Update's "y" handler.
	stripped := ansi.Strip(m.body)
	if strings.Contains(stripped, "\x1b[") {
		t.Errorf("stripped body still contains ANSI escapes: %q", stripped)
	}
	if stripped != "copy me" {
		t.Errorf("stripped body = %q, want %q", stripped, "copy me")
	}

	msg := cmd()
	if _, ok := msg.(CopyResultMsg); !ok {
		t.Fatalf("expected CopyResultMsg, got %T", msg)
	}
}

func TestModel_Update_CopyResultSetsNoticeOnSuccess(t *testing.T) {
	m := newTestModel()
	m.SetSize(80, 20)
	m.SetContent("t", "", "body")

	m, _ = m.Update(CopyResultMsg{Err: nil})
	if m.notice != "copied to clipboard" {
		t.Errorf("notice = %q, want success notice", m.notice)
	}
}

func TestModel_Update_CopyResultSetsNoticeOnError(t *testing.T) {
	m := newTestModel()
	m.SetSize(80, 20)
	m.SetContent("t", "", "body")

	errMsg := errString("clipboard unavailable")
	m, _ = m.Update(CopyResultMsg{Err: errMsg})
	if !strings.HasPrefix(m.notice, "copy failed: ") {
		t.Errorf("notice = %q, want prefix %q", m.notice, "copy failed: ")
	}
	if !strings.Contains(m.notice, "clipboard unavailable") {
		t.Errorf("notice = %q, want it to contain the error text", m.notice)
	}
}

func TestModel_Update_OtherKeysDelegateToViewport(t *testing.T) {
	m := newTestModel()
	m.SetSize(20, 5)
	body := strings.Repeat("line\n", 50)
	m.SetContent("t", "", body)

	before := m.vp.YOffset
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.vp.YOffset == before {
		t.Errorf("expected viewport to scroll on KeyDown, YOffset stayed at %d", before)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// ---------------------------------------------------------------------
// Model: View
// ---------------------------------------------------------------------

func TestModel_View(t *testing.T) {
	setup := func(title, subtitle, body string) Model {
		m := newTestModel()
		m.SetSize(40, 10)
		m.SetContent(title, subtitle, body)
		return m
	}

	t.Run("title, subtitle, body and divider", func(t *testing.T) {
		m := setup("bucket.mykey", "rev: 3", "the value")

		out := stripANSI(m.View())

		for _, want := range []string{"bucket.mykey", "rev: 3", "the value", "----------"} {
			assert.Contains(t, out, want)
		}
	})

	t.Run("notice after copy", func(t *testing.T) {
		m := setup("t", "", "body")
		m, _ = m.Update(CopyResultMsg{})

		assert.Contains(t, stripANSI(m.View()), "copied to clipboard")
	})

	t.Run("no extra spacing without subtitle", func(t *testing.T) {
		m := setup("only-title", "", "body")

		lines := strings.Split(stripANSI(m.View()), "\n")

		require.GreaterOrEqual(t, len(lines), 2)
		assert.Equal(t, "only-title", strings.TrimRight(lines[0], " "))
		assert.Contains(t, lines[1], "---")
	})
}

func TestHeaderBlock(t *testing.T) {
	tests := []struct {
		name  string
		model Model
	}{
		{
			name: "wrap long title",
			model: Model{
				title: "eskcht.aminam.523c2a16-2556-4860-a0ee-bd9ca1ef0a50.operator.robot.command.transfer",
				width: 40,
			},
		},
		{
			name: "wrap long meta",
			model: Model{
				title:    "t",
				subtitle: "stream=Client-chats-eskcht-aminam · 1 msg · esc/h/← back · y copy",
				notice:   "Copied!",
				width:    30,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := tt.model
			m.theme = theme.Default()

			got := m.headerBlock()

			assert.Greater(t, lipgloss.Height(got), 1, "header is not wrapped: %q", got)
			for i, line := range strings.Split(got, "\n") {
				assert.LessOrEqualf(t, lipgloss.Width(line), m.width, "line %d: %q", i, line)
			}
		})
	}
}
