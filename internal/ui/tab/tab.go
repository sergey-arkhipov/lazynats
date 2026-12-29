// Package tab defines the contract between the root model and a top-level tab.
package tab

import (
	"context"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"lazynats/internal/ui/statusbar"
)

const actionTimeout = 10 * time.Second

// Page is one top-level tab. The root model knows nothing about its contents.
type Page interface {
	Title() string
	Init() tea.Cmd
	Update(tea.Msg) (Page, tea.Cmd)
	Resize(width, height int) Page
	View() string

	// Refresh resets filters and reloads data.
	Refresh() (Page, tea.Cmd)
	// Filtering reports that keys are being typed into a filter,
	// so global hotkeys must not be intercepted.
	Filtering() bool
	Hints() []statusbar.Hint
}

// NewKey opens the create dialog of the focused view.
var NewKey = key.NewBinding(
	key.WithKeys("n"), // same keys as the former global New
	key.WithHelp("n", "new"),
)

// DeleteKey opens the create dialog of the focused view.
var DeleteKey = key.NewBinding(
	key.WithKeys("d"), // same keys as the former global New
	key.WithHelp("n", "delete"),
)

// ActionDoneMsg is the result of a create/delete command.
type ActionDoneMsg struct {
	Owner   string // Title of the page that started the action
	Gen     int    // connection generation
	Err     error
	Success string // banner text on success
}

// Action runs a NATS command with a timeout and reports the result.
func Action(owner string, gen int, success string, run func(context.Context) error) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		return ActionDoneMsg{Owner: owner, Gen: gen, Err: run(ctx), Success: success}
	}
}
