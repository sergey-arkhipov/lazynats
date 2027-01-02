package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// restoreLog возвращает глобальный логгер в исходное состояние.
func restoreLog(t *testing.T) {
	t.Helper()
	w, prefix, flags := log.Writer(), log.Prefix(), log.Flags()
	t.Cleanup(func() {
		log.SetOutput(w)
		log.SetPrefix(prefix)
		log.SetFlags(flags)
	})
}

func TestSetupSuccess(t *testing.T) {
	s, err := server.NewServer(&server.Options{
		Host:      "127.0.0.1",
		Port:      -1,
		JetStream: true,
		StoreDir:  t.TempDir(),
		NoLog:     true,
		NoSigs:    true,
	})
	require.NoError(t, err, "cannot create nats server")
	go s.Start()
	require.True(t, s.ReadyForConnections(5*time.Second), "server not ready in time")
	t.Cleanup(s.Shutdown)

	tmpDir := t.TempDir()
	themePath := filepath.Join(tmpDir, "theme.yaml")
	cfgPath := filepath.Join(tmpDir, "config.yaml")

	require.NoError(t, os.WriteFile(themePath, []byte(""), 0o644))
	require.NoError(t, os.WriteFile(cfgPath,
		[]byte("nats_url: "+s.ClientURL()+"\ntheme_path: "+themePath+"\n"), 0o644))

	deps, err := Setup(Options{ConfigPath: cfgPath})
	require.NoError(t, err, "cannot setup")
	t.Cleanup(deps.Client.Close)

	assert.Equal(t, s.ClientURL(), deps.Cfg.NatsURL, "nats url mismatch")
	assert.NotNil(t, deps.Client, "client should be set")
	assert.NotNil(t, deps.Model, "model should be set")

	streams, err := deps.Client.ListStreams(t.Context())
	require.NoError(t, err, "cannot list streams")
	assert.Empty(t, streams, "expected no streams")
}

func TestSetupErrors(t *testing.T) {
	t.Run("invalid config", func(t *testing.T) {
		badConfig := filepath.Join(t.TempDir(), "bad.yaml")
		require.NoError(t, os.WriteFile(badConfig, []byte("not: valid: yaml: ["), 0o644))

		_, err := Setup(Options{ConfigPath: badConfig})
		require.Error(t, err, "expected error on invalid config")
		assert.Contains(t, err.Error(), "load config")
	})

	t.Run("invalid theme", func(t *testing.T) {
		// This test assumes theme.Load returns an error for malformed theme files.
		// If your theme loader falls back to defaults for invalid files,
		// adjust the assertion or remove this test.
		tmpDir := t.TempDir()
		cfgPath := filepath.Join(tmpDir, "config.yaml")
		themePath := filepath.Join(tmpDir, "bad-theme.yaml")

		require.NoError(t, os.WriteFile(cfgPath,
			[]byte("nats_url: nats://127.0.0.1:4222\ntheme_path: "+themePath+"\n"), 0o644))
		require.NoError(t, os.WriteFile(themePath, []byte("invalid: yaml: syntax: ["), 0o644))

		_, err := Setup(Options{ConfigPath: cfgPath})
		require.Error(t, err, "expected error on invalid theme")
		assert.Contains(t, err.Error(), "load theme")
	})

	t.Run("nats connection failed", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "config.yaml")
		// Port 1 is extremely unlikely to accept NATS connections.
		require.NoError(t, os.WriteFile(cfgPath, []byte("nats_url: nats://127.0.0.1:1\n"), 0o644))

		_, err := Setup(Options{
			ConfigPath:     cfgPath,
			ConnectTimeout: 200 * time.Millisecond,
		})
		require.Error(t, err, "expected error on unreachable nats")
		assert.Contains(t, err.Error(), "connect to nats")
	})

	t.Run("run propagates setup error", func(t *testing.T) {
		badConfig := filepath.Join(t.TempDir(), "bad.yaml")
		require.NoError(t, os.WriteFile(badConfig, []byte("not: valid: yaml: ["), 0o644))

		err := Run(Options{ConfigPath: badConfig})
		require.Error(t, err, "expected error from Run on invalid config")
		assert.Contains(t, err.Error(), "load config")
	})
}

func TestSetupLogging(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		restoreLog(t)
		t.Setenv("DEBUG", "")
		path := filepath.Join(t.TempDir(), "debug.log")

		c, err := setupLogging(path)
		require.NoError(t, err, "expected filepath exist")
		require.NoError(t, c.Close(), "cannot close log file")
		assert.Equal(t, io.Discard, log.Writer(), "log output is not discarded")

		_, err = os.Stat(path)
		assert.ErrorIs(t, err, os.ErrNotExist, "log file must not exist")
	})

	t.Run("enabled", func(t *testing.T) {
		restoreLog(t)
		t.Setenv("DEBUG", "1")
		path := filepath.Join(t.TempDir(), "debug.log")

		c, err := setupLogging(path)
		require.NoError(t, err, "cannot setup logging")
		log.Print("hello")
		require.NoError(t, c.Close(), "cannot close log file")

		data, err := os.ReadFile(path)
		require.NoError(t, err, "cannot read log file")
		s := string(data)
		assert.Contains(t, s, "dbg", "log content missing prefix")
		assert.Contains(t, s, "hello", "log content missing message")
	})

	t.Run("open error", func(t *testing.T) {
		restoreLog(t)
		t.Setenv("DEBUG", "1")

		// каталог нельзя открыть на запись как файл
		_, err := setupLogging(t.TempDir())
		require.Error(t, err, "expected error when opening a directory as log file")
	})
}
