package natsclient

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

// startJetStreamServer starts an embedded, JetStream-enabled NATS server
// on a random free port for the duration of the test, and shuts it down
// via t.Cleanup.
func startJetStreamServer(t *testing.T) string {
	t.Helper()
	return startServer(t, true)
}

// startPlainServer starts an embedded NATS server WITHOUT JetStream
// enabled. Used to exercise Connect()'s "jetstream account info" error
// path against a real (but JetStream-less) server.
func startPlainServer(t *testing.T) string {
	t.Helper()
	return startServer(t, false)
}

func startServer(t *testing.T, jetStream bool) string {
	t.Helper()

	opts := &server.Options{
		Host:      "127.0.0.1",
		Port:      -1, // random free port, avoids collisions between tests
		JetStream: jetStream,
		StoreDir:  t.TempDir(),
		NoLog:     true,
		NoSigs:    true,
	}

	srv, err := server.NewServer(opts)
	require.NoError(t, err, "expected new nats server")
	srv.Start()
	t.Cleanup(srv.Shutdown)
	require.True(t, srv.ReadyForConnections(5*time.Second), "expected server ready")
	return srv.ClientURL()
}

// NewNatsClient [TODO:description]
func NewNatsClient(t *testing.T) *Client {
	t.Helper()
	url := startServer(t, true)
	c, err := Connect(t.Context(), Options{URL: url})
	require.NoError(t, err, "expected connect")
	t.Cleanup(func() { c.Close() })
	return c
}

// seedKV puts a value into an existing KV bucket using an independent
// connection, so tests aren't relying on any Client method beyond the
// one actually under test.
func seedKV(t *testing.T, c *Client, bucket, key, value string) {
	t.Helper()

	kv, err := c.js.KeyValue(t.Context(), bucket)
	require.NoError(t, err, "expected open bucket")
	_, err = kv.Put(context.Background(), key, []byte(value))
	require.NoError(t, err, "expected put key")
}

func seedKeyValue(t *testing.T, c *Client, bucket, key, value string) {
	t.Helper()

	kv, err := c.js.KeyValue(context.Background(), bucket)
	require.NoError(t, err, "expected open bucket")
	_, err = kv.Put(context.Background(), key, []byte(value))
	require.NoError(t, err, "expected put key")
}

// createBucketWithConfig creates a KV bucket with an explicit config
// using an independent connection, bypassing Client.CreateBucket. Used
// to set up a bucket whose config deliberately differs from what
// Client.CreateBucket would create, to exercise the real conflict path.
func createBucketWithConfig(t *testing.T, c *Client, cfg jetstream.KeyValueConfig) {
	t.Helper()

	_, err := c.js.CreateKeyValue(context.Background(), cfg)
	require.NoError(t, err, "expected create bucket")
}

// uniqueBucketName returns a KV bucket name that's unique to this test
// (and this run), so tests don't collide on shared state even if a
// server or test file is later reused/parallelized. NATS KV bucket
// names allow letters, digits, dashes and underscores, so the test
// name is sanitized and a nanosecond-resolution suffix is appended.
func uniqueBucketName(t *testing.T, prefix string) string {
	t.Helper()
	safeName := strings.NewReplacer("/", "-", " ", "_").Replace(t.Name())
	return fmt.Sprintf("%s-%s-%d", prefix, safeName, time.Now().UnixNano())
}

// publish helper
func publish(t *testing.T, c *Client, subject string) {
	t.Helper()
	if err := c.nc.Publish(subject, []byte("test")); err != nil {
		t.Fatalf("publish to %q: %v", subject, err)
	}
}

func createStream(t *testing.T, c *Client, name string, retention jetstream.RetentionPolicy, subjects ...string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	_, err := c.js.CreateStream(ctx, jetstream.StreamConfig{
		Name:      name,
		Subjects:  subjects,
		Retention: retention,
	})
	require.NoError(t, err, "expected create stream")
}

func publishMessages(t *testing.T, client *Client, subject string, payloads ...[]byte) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	for _, p := range payloads {
		_, err := client.js.Publish(ctx, subject, p)
		require.NoError(t, err, "expected publish message")

	}
}

// PrepareStream create JetStream and publish msg.
func PrepareStream(t *testing.T, c *Client, stream, subject string, messages [][]byte) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	_, err := c.js.CreateStream(ctx, jetstream.StreamConfig{
		Name:     stream,
		Subjects: []string{subject},
	})
	require.NoError(t, err, "expected create stream")

	for _, data := range messages {
		_, err := c.js.Publish(ctx, subject, data)
		require.NoError(t, err, "expected publish message")

	}
}

// PrepareBucket creates a bucket and (optionally) puts a key into it
// directly via nats.go/jetstream, in order to test natsclient wrappers
// against pre-existing data.
func PrepareBucket(t *testing.T, c *Client, bucket, key string, value []byte) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	kv, err := c.js.CreateKeyValue(ctx, jetstream.KeyValueConfig{
		Bucket:  bucket,
		History: 5,
	})
	require.NoError(t, err, "expected create bucket")

	if key != "" {
		_, err := kv.Put(ctx, key, value)
		require.NoError(t, err, "expected put keyValue")

	}
}
