package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lazynats/internal/config"
	"lazynats/internal/ui/connswitch"
)

// startTokenServer starts a JetStream server; a non-empty token is required to connect.
func startTokenServer(t *testing.T, token string) string {
	t.Helper()
	s, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: -1, Authorization: token,
		JetStream: true, StoreDir: t.TempDir(), NoLog: true, NoSigs: true,
	})
	require.NoError(t, err)
	s.Start()
	t.Cleanup(s.Shutdown)
	require.True(t, s.ReadyForConnections(5*time.Second))
	return s.ClientURL()
}

func writeConfig(t *testing.T, url string) string {
	t.Helper()
	t.Setenv("LAZYNATS_NATS_URL", "")
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("nats_url: "+url+"\n"), 0o600))
	return path
}

// headless replaces the terminal with the given input.
func headless(input string) []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithInput(strings.NewReader(input)), tea.WithOutput(io.Discard)}
}

func TestSetup_WrongToken(t *testing.T) {
	url := startTokenServer(t, "secret")

	_, err := Setup(Options{ConfigPath: writeConfig(t, url), JWT: "wrong"})

	assert.ErrorContains(t, err, "connect to nats")
}

// The --jwt token must reach the startup server only.
func TestSetup_TokenIsNotSentToOtherServers(t *testing.T) {
	url := startTokenServer(t, "secret")
	other := startTokenServer(t, "secret")

	deps, err := Setup(Options{ConfigPath: writeConfig(t, url), JWT: "secret"})
	require.NoError(t, err)
	defer deps.Client.Close()

	_, cmd := deps.Model.Update(connswitch.RequestMsg{Conn: config.Connection{URL: other}})
	result, ok := cmd().(connswitch.ResultMsg)
	require.True(t, ok)
	assert.Error(t, result.Err)
}

func TestRunQuit(t *testing.T) {
	url := startTokenServer(t, "")

	err := Run(Options{ConfigPath: writeConfig(t, url)}, headless("q")...)

	assert.NoError(t, err)
}

func TestRunError(t *testing.T) {
	t.Run("tui error", func(t *testing.T) {
		url := startTokenServer(t, "")
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		err := Run(Options{ConfigPath: writeConfig(t, url)},
			append(headless(""), tea.WithContext(ctx))...)

		assert.ErrorContains(t, err, "run tui")
	})
	t.Run("debug error", func(t *testing.T) {
		url := startTokenServer(t, "")
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		// setupLogging("debug.log") uses a relative path; make it a directory
		// so opening it as a file fails.
		t.Setenv("DEBUG", "true")
		t.Chdir(t.TempDir())
		require.NoError(t, os.Mkdir("debug.log", 0o755))

		err := Run(Options{ConfigPath: writeConfig(t, url)},
			append(headless(""), tea.WithContext(ctx))...)

		assert.ErrorContains(t, err, "is a directory")
	})
}
