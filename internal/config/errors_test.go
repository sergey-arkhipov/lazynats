package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadContent(t *testing.T, content string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return Load(path)
}

func TestLoad_Errors(t *testing.T) {
	tests := []struct {
		name, content, want string
	}{
		{"wrong type", "connections: 5\n", "parse config"},
		{"connection without url", "connections:\n  - url: nats://a:4222\n  - name: b\n", "connections[1]: url is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadContent(t, tt.content)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoad_Connections(t *testing.T) {
	t.Setenv("LAZYNATS_NATS_URL", "")

	cfg, err := loadContent(t, "connections:\n  - url: nats://a:4222\n  - name: b\n    url: nats://b:4222\n")

	require.NoError(t, err)
	assert.Equal(t, "nats://a:4222", cfg.NatsURL, "first connection is used at startup")
	assert.Equal(t, "connection 1", cfg.Connections[0].Name)
	assert.Equal(t, cfg.Connections, cfg.ConnectionList())
}

func TestConnectionListAddsStartupURL(t *testing.T) {
	cfg := Config{NatsURL: "nats://x:4222", Connections: []Connection{{Name: "a", URL: "nats://a:4222"}}}

	assert.Equal(t, []Connection{
		{Name: "default", URL: "nats://x:4222"},
		{Name: "a", URL: "nats://a:4222"},
	}, cfg.ConnectionList())
}

// Without a home directory the paths cannot be resolved.
func TestNoHomeDir(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	_, err := DefaultPath()
	assert.ErrorContains(t, err, "determine user config dir")
	assert.Equal(t, "~/config.yaml", expandHome("~/config.yaml"))
}
