// Package app wires application dependencies (config, NATS connection, theme)
// and starts the bubbletea program.
package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"lazynats/internal/config"
	"lazynats/internal/natsclient"
	"lazynats/internal/ui/root"
	"lazynats/internal/ui/theme"
)

// Options holds application startup parameters.
type Options struct {
	ConfigPath     string
	ConnectTimeout time.Duration
	natsclient.Options
}

// Run is the entry point for cmd/lazynats/main.go. Extra program options
// let tests replace the terminal.
func Run(opts Options, programOpts ...tea.ProgramOption) error {
	deps, err := Setup(opts)
	if err != nil {
		return err
	}
	// Debug log: включается переменной окружения DEBUG
	if os.Getenv("DEBUG") != "" {
		f, err := tea.LogToFile("debug.log", "dbg")
		if err != nil {
			fmt.Println("log:", err)
			os.Exit(1)
		}
		defer func() { _ = f.Close }()
	} else {
		log.SetOutput(io.Discard)
	}
	p := tea.NewProgram(deps.Model, append([]tea.ProgramOption{tea.WithAltScreen()}, programOpts...)...)
	final, err := p.Run()
	// The connection may have been switched, so close the current one.
	if m, ok := final.(root.Model); ok {
		m.Client().Close()
	} else {
		deps.Client.Close()
	}
	if err != nil {
		return fmt.Errorf("run tui: %w", err)
	}
	return nil
}

// Dependencies holds wired application dependencies.
// It is returned by Setup so that initialization logic can be unit-tested
// independently of the interactive TUI.
type Dependencies struct {
	Cfg    config.Config
	Theme  theme.Theme
	Client *natsclient.Client
	Model  tea.Model
}

// Setup wires all application dependencies (config, theme, NATS client, root model).
// It is separated from Run so that initialization logic can be unit-tested
// without starting the interactive TUI.
func Setup(opts Options) (*Dependencies, error) {
	cfg, err := config.Load(opts.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	th, err := theme.Load(cfg.ThemePath)
	if err != nil {
		return nil, fmt.Errorf("load theme: %w", err)
	}

	timeout := opts.ConnectTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	// The --jwt token applies to the startup server only: it must not be
	// sent to other servers picked later.
	dial := func(conn config.Connection) (*natsclient.Client, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		o := natsclient.Options{URL: conn.URL, JWT: conn.Token, ConfigPath: opts.Options.ConfigPath}
		if conn.URL == cfg.NatsURL && opts.JWT != "" {
			o.JWT = opts.JWT
		}
		return natsclient.Connect(ctx, o)
	}

	conns := cfg.ConnectionList()
	var start config.Connection
	for _, c := range conns {
		if c.URL == cfg.NatsURL {
			start = c
			break
		}
	}
	client, err := dial(start)
	if err != nil {
		return nil, fmt.Errorf("connect to nats %q: %w", natsclient.RedactURL(cfg.NatsURL), err)
	}

	m := root.New(client, th).WithConnections(conns, start.URL, dial)

	return &Dependencies{
		Cfg:    cfg,
		Theme:  th,
		Client: client,
		Model:  m,
	}, nil
}
