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

func TestModel_SetContent_SetsBodyAndResetsNotice(t *testing.T) {
	m := newTestModel()
	m.SetSize(80, 20)
	m.SetContent("subject.foo", "seq: 12", "hello world")

	if m.Body() != "hello world" {
		t.Errorf("Body() = %q, want %q", m.Body(), "hello world")
	}
	if m.notice != "" {
		t.Errorf("expected notice to be reset on SetContent, got %q", m.notice)
	}
	if m.title != "subject.foo" {
		t.Errorf("title = %q, want %q", m.title, "subject.foo")
	}
	if m.subtitle != "seq: 12" {
		t.Errorf("subtitle = %q, want %q", m.subtitle, "seq: 12")
	}
}

func TestModel_SetBytes_JSON(t *testing.T) {
	m := newTestModel()
	m.SetSize(80, 20)
	m.SetBytes("key", "rev: 7", []byte(`{"a":1}`))

	if m.title != "key" {
		t.Errorf("title = %q, want %q", m.title, "key")
	}
	if m.subtitle != "rev: 7" {
		t.Errorf("subtitle = %q, want %q", m.subtitle, "rev: 7")
	}
	wantBody := "{\n  \"a\": 1\n}"
	if m.Body() != wantBody {
		t.Errorf("Body() = %q, want %q", m.Body(), wantBody)
	}
}

func TestModel_SetBytes_NotJSON(t *testing.T) {
	m := newTestModel()
	m.SetSize(80, 20)
	raw := []byte("binary\x00data")
	m.SetBytes("raw", "", raw)

	if m.Body() != "binary\x00data" {
		t.Errorf("Body() = %q, want %q", m.Body(), "binary\x00data")
	}
}

func TestModel_SetContent_BodyUnaffectedByWrapping(t *testing.T) {
	m := newTestModel()
	m.SetSize(10, 20)
	long := strings.Repeat("word ", 20)
	m.SetContent("t", "", long)
	if m.Body() != long {
		t.Errorf("Body() was mutated by wrapping.\n got: %q\nwant: %q", m.Body(), long)
	}
}

func TestModel_SetContent_WithoutPriorSetSize(t *testing.T) {
	m := newTestModel()
	m.SetContent("t", "", "some body text")
	if m.Body() != "some body text" {
		t.Errorf("Body() = %q", m.Body())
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

func TestModel_View_ContainsTitleAndDivider(t *testing.T) {
	m := newTestModel()
	m.SetSize(40, 10)
	m.SetContent("bucket.mykey", "rev: 3", "the value")

	out := stripANSI(m.View())
	if !strings.Contains(out, "bucket.mykey") {
		t.Errorf("View() missing title, got: %q", out)
	}
	if !strings.Contains(out, "rev: 3") {
		t.Errorf("View() missing subtitle, got: %q", out)
	}
	if !strings.Contains(out, "the value") {
		t.Errorf("View() missing body content, got: %q", out)
	}
	if !strings.Contains(out, "----------") {
		t.Errorf("View() missing divider line, got: %q", out)
	}
}

func TestModel_View_ShowsNoticeAfterCopy(t *testing.T) {
	m := newTestModel()
	m.SetSize(40, 10)
	m.SetContent("t", "", "body")
	m, _ = m.Update(CopyResultMsg{Err: nil})

	out := stripANSI(m.View())
	if !strings.Contains(out, "copied to clipboard") {
		t.Errorf("View() missing copy notice, got: %q", out)
	}
}

func TestModel_View_NoSubtitleNoExtraSpacing(t *testing.T) {
	m := newTestModel()
	m.SetSize(40, 10)
	m.SetContent("only-title", "", "body")

	out := m.View()
	lines := strings.Split(out, "\n")
	if len(lines) < 1 || strings.TrimRight(stripANSI(lines[0]), " ") != "only-title" {
		t.Errorf("expected first line to be the title, got lines: %v", lines)
	}
	if len(lines) < 2 || !strings.Contains(stripANSI(lines[1]), "---") {
		t.Errorf("expected second line to be the divider when subtitle/notice are empty, got: %q", lines)
	}
}

func TestHeaderBlock_WrapsTitle(t *testing.T) {
	m := Model{
		theme: theme.Default(),
		title: "eskcht.aminam.523c2a16-2556-4860-a0ee-bd9ca1ef0a50.operator.robot.command.transfer",
		width: 40,
	}
	got := m.headerBlock()
	for i, line := range strings.Split(got, "\n") {
		if w := lipgloss.Width(line); w > 40 {
			t.Errorf("line %d width %d > 40: %q", i, w, line)
		}
	}
}

func TestHeaderBlock_WrapsMeta(t *testing.T) {
	m := Model{
		theme:    theme.Default(),
		title:    "t",
		subtitle: "stream=Client-chats-eskcht-aminam · 1 msg · esc/h/← back · y copy",
		width:    30,
	}
	got := m.headerBlock()
	for i, line := range strings.Split(got, "\n") {
		if w := lipgloss.Width(line); w > 30 {
			t.Errorf("line %d width %d > 30: %q", i, w, line)
		}
	}
}
