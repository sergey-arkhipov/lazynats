package natsclient

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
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
	if err != nil {
		t.Fatalf("failed to create embedded nats server: %v", err)
	}
	srv.Start()
	t.Cleanup(srv.Shutdown)

	if !srv.ReadyForConnections(5 * time.Second) {
		t.Fatal("embedded nats server did not become ready in time")
	}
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
func seedKV(t *testing.T, url, bucket, key, value string) {
	t.Helper()

	nc, err := nats.Connect(url)
	require.NoError(t, err, "expected connect")
	defer nc.Close()

	js, err := jetstream.New(nc)
	require.NoError(t, err, "expected jetstream")
	kv, err := js.KeyValue(context.Background(), bucket)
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
func createBucketWithConfig(t *testing.T, url string, cfg jetstream.KeyValueConfig) {
	t.Helper()

	nc, err := nats.Connect(url)
	require.NoError(t, err, "expected connect")
	defer nc.Close()

	js, err := jetstream.New(nc)
	require.NoError(t, err, "expected jetstream")
	_, err = js.CreateKeyValue(context.Background(), cfg)
	require.NoError(t, err, "expected create bucket")
}

func newTestClient(t *testing.T, url string) *Client {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	opt := Options{URL: url}
	c, err := Connect(ctx, opt)
	require.NoError(t, err, "expected connect")
	t.Cleanup(c.Close)
	return c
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

// ---------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------

func createStream(t *testing.T, url, name string, retention jetstream.RetentionPolicy, subjects ...string) {
	t.Helper()

	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatalf("nats connect: %v", err)
	}
	defer nc.Close()

	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatalf("jetstream new: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = js.CreateStream(ctx, jetstream.StreamConfig{
		Name:      name,
		Subjects:  subjects,
		Retention: retention,
	})
	if err != nil {
		t.Fatalf("create stream %q: %v", name, err)
	}
}

func publishMessages(t *testing.T, url, subject string, payloads ...[]byte) {
	t.Helper()

	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatalf("nats connect: %v", err)
	}
	defer nc.Close()

	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatalf("jetstream new: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for _, p := range payloads {
		if _, err := js.Publish(ctx, subject, p); err != nil {
			t.Fatalf("publish to %q: %v", subject, err)
		}
	}
}
