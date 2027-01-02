package natsclient

import (
	"context"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func mustConnect(t *testing.T, o Options) *Client {
	t.Helper()
	c, err := Connect(testContext(t), o)
	require.NoError(t, err)
	t.Cleanup(c.Close)
	return c
}

func startTokenServer(t *testing.T, token string) string {
	t.Helper()
	s, err := server.NewServer(&server.Options{
		Host:          "127.0.0.1",
		Port:          server.RANDOM_PORT,
		Authorization: token,
		JetStream:     true,
		StoreDir:      t.TempDir(),
		NoLog:         true,
		NoSigs:        true,
	})
	require.NoError(t, err)

	go s.Start()
	t.Cleanup(func() {
		s.Shutdown()
		s.WaitForShutdown()
	})
	require.True(t, s.ReadyForConnections(5*time.Second), "server is not ready")

	return s.Addr().String()
}

// ---------------------------------------------------------------------
// Connect
// ---------------------------------------------------------------------

func TestConnect_Success(t *testing.T) {
	url := startJetStreamServer(t)

	c := mustConnect(t, Options{URL: url})

	assert.Equal(t, nats.CONNECTED, c.Status())
	assert.NotEmpty(t, c.ConnectedURL())
}

func TestConnect_Errors(t *testing.T) {
	tests := []struct {
		name    string
		url     func(t *testing.T) string
		wantErr string
	}{
		{
			name:    "invalid URL",
			url:     func(*testing.T) string { return "not valid URL" },
			wantErr: "connect to nats",
		},
		{
			name:    "JetStream not enabled",
			url:     startPlainServer,
			wantErr: "jetstream account info",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Connect(testContext(t), Options{URL: tt.url(t)})

			require.ErrorContains(t, err, tt.wantErr)
			assert.Nil(t, c)
		})
	}
}

func TestConnect_CancelledContext(t *testing.T) {
	url := startJetStreamServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c, err := Connect(ctx, Options{URL: url})

	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, c)
}

func TestConnect_ErrorHidesCredentials(t *testing.T) {
	_, err := Connect(testContext(t), Options{URL: "nats://s3cr3t@127.0.0.1:1"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "xxxxx@127.0.0.1:1")
	assert.NotContains(t, err.Error(), "s3cr3t")
}

func TestConnect_Token(t *testing.T) {
	addr := startTokenServer(t, "s3cr3t")

	t.Run("valid token", func(t *testing.T) {
		c := mustConnect(t, Options{URL: "nats://" + addr, JWT: "s3cr3t"})

		assert.Equal(t, nats.CONNECTED, c.Status())
	})

	t.Run("wrong token", func(t *testing.T) {
		_, err := Connect(testContext(t), Options{URL: "nats://" + addr, JWT: "wrong"})

		require.ErrorIs(t, err, nats.ErrAuthorization)
	})

	t.Run("token in URL is hidden", func(t *testing.T) {
		c := mustConnect(t, Options{URL: "nats://s3cr3t@" + addr})

		assert.Equal(t, "nats://xxxxx@"+addr, c.ConnectedURL())
	})
}

// ---------------------------------------------------------------------
// Close / Status / ConnectedURL
// ---------------------------------------------------------------------

func TestClient_Close(t *testing.T) {
	url := startJetStreamServer(t)
	c := mustConnect(t, Options{URL: url})

	c.Close()

	assert.Equal(t, nats.CLOSED, c.Status())
	assert.Empty(t, c.ConnectedURL())
	assert.NotPanics(t, c.Close, "second Close()")
}

func TestClient_ZeroValue(t *testing.T) {
	c := &Client{}

	assert.Equal(t, nats.CLOSED, c.Status())
	assert.Empty(t, c.ConnectedURL())
	assert.NotPanics(t, c.Close)
}

// ---------------------------------------------------------------------
// RedactURL
// ---------------------------------------------------------------------

func TestRedactURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"empty", "", ""},
		{"no credentials", "nats://host:4222", "nats://host:4222"},
		{"user and password", "nats://user:pass@host:4222", "nats://xxxxx@host:4222"},
		{"token", "nats://s3cr3t@host:4222", "nats://xxxxx@host:4222"},
		{"no scheme", "user:pass@host:4222", "xxxxx@host:4222"},
		{"@ in password", "nats://user:p@ss@host:4222", "nats://xxxxx@host:4222"},
		{
			name: "list",
			raw:  "nats://user:pass@h1:4222,nats://h2:4222,token@h3:4222",
			want: "nats://xxxxx@h1:4222,nats://h2:4222,xxxxx@h3:4222",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, RedactURL(tt.raw))
		})
	}
}
