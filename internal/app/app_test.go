package app

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetup_InvalidConfig(t *testing.T) {
	tmpDir := t.TempDir()
	badConfig := filepath.Join(tmpDir, "bad.yaml")
	require.NoError(t, os.WriteFile(badConfig, []byte("not: valid: yaml: ["), 0o644))

	_, err := Setup(Options{ConfigPath: badConfig})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

func TestSetup_InvalidTheme(t *testing.T) {
	// This test assumes theme.Load returns an error for malformed theme files.
	// If your theme loader falls back to defaults for invalid files,
	// adjust the assertion or remove this test.
	tmpDir := t.TempDir()

	cfgPath := filepath.Join(tmpDir, "config.yaml")
	themePath := filepath.Join(tmpDir, "bad-theme.yaml")

	require.NoError(t, os.WriteFile(cfgPath, []byte("nats_url: nats://127.0.0.1:4222\ntheme_path: "+themePath+"\n"), 0o644))
	require.NoError(t, os.WriteFile(themePath, []byte("invalid: yaml: syntax: ["), 0o644))

	_, err := Setup(Options{ConfigPath: cfgPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load theme")
}

func TestSetup_NATSConnectionFailed(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")
	// Port 1 is extremely unlikely to accept NATS connections.
	require.NoError(t, os.WriteFile(cfgPath, []byte("nats_url: nats://127.0.0.1:1\n"), 0o644))

	_, err := Setup(Options{
		ConfigPath:     cfgPath,
		ConnectTimeout: 200 * time.Millisecond,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "connect to nats")
}

func TestSetup_Success(t *testing.T) {
	s, err := server.NewServer(&server.Options{
		Host:      "127.0.0.1",
		Port:      -1,
		JetStream: true,
		StoreDir:  t.TempDir(),
		NoLog:     true,
		NoSigs:    true,
	})
	require.NoError(t, err)
	go s.Start()
	require.True(t, s.ReadyForConnections(5*time.Second))
	t.Cleanup(s.Shutdown)

	tmpDir := t.TempDir()
	themePath := filepath.Join(tmpDir, "theme.yaml")
	cfgPath := filepath.Join(tmpDir, "config.yaml")

	require.NoError(t, os.WriteFile(themePath, []byte(""), 0o644))
	require.NoError(t, os.WriteFile(cfgPath,
		[]byte("nats_url: "+s.ClientURL()+"\ntheme_path: "+themePath+"\n"), 0o644))

	deps, err := Setup(Options{ConfigPath: cfgPath})
	require.NoError(t, err)

	assert.Equal(t, s.ClientURL(), deps.Cfg.NatsURL)
	assert.NotNil(t, deps.Client)
	assert.NotNil(t, deps.Model)
	streams, err := deps.Client.ListStreams(context.Background())
	require.NoError(t, err)
	assert.Empty(t, streams)
}

func TestRun_SetupErrorPropagates(t *testing.T) {
	tmpDir := t.TempDir()
	badConfig := filepath.Join(tmpDir, "bad.yaml")
	require.NoError(t, os.WriteFile(badConfig, []byte("not: valid: yaml: ["), 0o644))

	err := Run(Options{ConfigPath: badConfig})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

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

func TestSetupLogging(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		restoreLog(t)
		t.Setenv("DEBUG", "")
		path := filepath.Join(t.TempDir(), "debug.log")

		c, err := setupLogging(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
		if log.Writer() != io.Discard {
			t.Error("log output is not discarded")
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("log file must not exist, stat err = %v", err)
		}
	})

	t.Run("enabled", func(t *testing.T) {
		restoreLog(t)
		t.Setenv("DEBUG", "1")
		path := filepath.Join(t.TempDir(), "debug.log")

		c, err := setupLogging(path)
		if err != nil {
			t.Fatal(err)
		}
		log.Print("hello")
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(data); !strings.Contains(s, "dbg") || !strings.Contains(s, "hello") {
			t.Errorf("unexpected log content: %q", s)
		}
	})

	t.Run("open error", func(t *testing.T) {
		restoreLog(t)
		t.Setenv("DEBUG", "1")

		// каталог нельзя открыть на запись как файл
		if _, err := setupLogging(t.TempDir()); err == nil {
			t.Fatal("expected error")
		}
	})
}
