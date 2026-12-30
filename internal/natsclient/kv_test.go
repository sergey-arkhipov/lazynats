package natsclient

import (
	"context"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

// ---------------------------------------------------------------------
// ListBuckets
// ---------------------------------------------------------------------

func TestListBuckets(t *testing.T) {
	t.Run("empty initially", func(t *testing.T) {
		url := startJetStreamServer(t)
		c := newTestClient(t, url)

		got, err := c.ListBuckets(t.Context())
		require.NoError(t, err, "cannot list buckets")
		assert.Empty(t, got, "expected empty bucket list")
	})

	t.Run("sorted by name", func(t *testing.T) {
		url := startJetStreamServer(t)
		c := newTestClient(t, url)

		base := uniqueBucketName(t, "b")
		for _, name := range []string{base + "-orders", base + "-config", base + "-sessions"} {
			err := c.CreateBucket(t.Context(), name)
			require.NoError(t, err, "cannot create bucket %q", name)
		}

		got, err := c.ListBuckets(t.Context())
		require.NoError(t, err, "cannot list buckets")
		require.Len(t, got, 3, "unexpected bucket count")

		wantOrder := []string{base + "-config", base + "-orders", base + "-sessions"}
		for i, want := range wantOrder {
			assert.Equal(t, want, got[i].Name, "bucket name at index %d", i)
		}
	})

	t.Run("fills values and bytes", func(t *testing.T) {
		url := startJetStreamServer(t)
		c := newTestClient(t, url)

		bucket := uniqueBucketName(t, "orders")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")
		seedKV(t, url, bucket, "a", "1")
		seedKV(t, url, bucket, "b", "2")

		got, err := c.ListBuckets(t.Context())
		require.NoError(t, err, "cannot list buckets")
		require.Len(t, got, 1, "expected a single bucket")

		assert.Equal(t, bucket, got[0].Name, "bucket name mismatch")
		assert.Equal(t, 2, got[0].Keys, "unexpected key count")
		assert.Equal(t, uint64(2), got[0].Values, "unexpected values count")
		assert.NotZero(t, got[0].Bytes, "expected non-zero bytes")
	})
}

// ---------------------------------------------------------------------
// CreateBucket
// ---------------------------------------------------------------------

func TestCreateBucket(t *testing.T) {
	t.Parallel()
	url := startJetStreamServer(t)
	c := newTestClient(t, url)

	t.Run("then appears in list", func(t *testing.T) {
		bucket := uniqueBucketName(t, "orders")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")

		got, err := c.ListBuckets(t.Context())
		require.NoError(t, err, "cannot list buckets")
		require.Len(t, got, 1, "expected a single bucket")
		assert.Equal(t, bucket, got[0].Name, "bucket name mismatch")
	})

	t.Run("same config is idempotent", func(t *testing.T) {
		bucket := uniqueBucketName(t, "orders")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")
		err = c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "second CreateBucket with identical config should be idempotent")
	})

	t.Run("fail create bucket with overlapping config", func(t *testing.T) {
		bucket := uniqueBucketName(t, "orders")
		createBucketWithConfig(t, url, jetstream.KeyValueConfig{Bucket: bucket, History: 5})
		err := c.CreateBucket(t.Context(), bucket)
		require.Error(t, err, "expected error creating bucket with conflicting config")
	})
}

// ---------------------------------------------------------------------
// DeleteBucket
// ---------------------------------------------------------------------

func TestDeleteBucket(t *testing.T) {
	t.Parallel()
	url := startJetStreamServer(t)
	c := newTestClient(t, url)

	t.Run("removes from list", func(t *testing.T) {
		bucket := uniqueBucketName(t, "orders")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")

		err = c.DeleteBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot delete bucket")

		got, err := c.ListBuckets(t.Context())
		require.NoError(t, err, "cannot list buckets")
		assert.Empty(t, got, "expected empty bucket list after delete")
	})

	t.Run("non-existent fails", func(t *testing.T) {
		bucket := uniqueBucketName(t, "does-not-exist")
		err := c.DeleteBucket(t.Context(), bucket)
		require.Error(t, err, "expected error deleting non-existent bucket")
	})
}

// ---------------------------------------------------------------------
// BucketKeys
// ---------------------------------------------------------------------

func TestBucketKeys(t *testing.T) {
	t.Parallel()
	url := startJetStreamServer(t)
	c := newTestClient(t, url)

	t.Run("returns sorted keys", func(t *testing.T) {
		bucket := uniqueBucketName(t, "orders")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")
		seedKV(t, url, bucket, "zeta", "1")
		seedKV(t, url, bucket, "alpha", "2")
		seedKV(t, url, bucket, "mid", "3")

		got, err := c.BucketKeys(t.Context(), bucket)
		require.NoError(t, err, "cannot list keys")
		assert.Equal(t, []string{"alpha", "mid", "zeta"}, got, "keys mismatch")
	})

	t.Run("empty bucket returns empty", func(t *testing.T) {
		bucket := uniqueBucketName(t, "orders")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")

		got, err := c.BucketKeys(t.Context(), bucket)
		require.NoError(t, err, "cannot list keys")
		assert.Empty(t, got, "expected empty keys")
	})

	t.Run("non-existent bucket fails", func(t *testing.T) {
		bucket := uniqueBucketName(t, "does-not-exist")
		got, err := c.BucketKeys(t.Context(), bucket)
		require.Error(t, err, "expected error on non-existent bucket")
		assert.Nil(t, got, "expected nil keys on error")
	})
}

// ---------------------------------------------------------------------
// DeleteKey
// ---------------------------------------------------------------------
func TestDeleteKey(t *testing.T) {
	t.Parallel()
	url := startJetStreamServer(t)
	c := newTestClient(t, url)

	tests := []struct {
		name    string
		bucket  string // пусто — создать бакет и засеять ключ
		key     string
		wantErr bool
	}{
		{name: "existing key", key: "zeta"},
		{name: "invalid key", key: "wrong key", wantErr: true},
		{name: "missing bucket", bucket: "non-existed", key: "zeta", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bucket := tt.bucket
			if bucket == "" {
				bucket = uniqueBucketName(t, "orders")
				err := c.CreateBucket(t.Context(), bucket)
				require.NoError(t, err, "cannot create bucket")
				seedKV(t, url, bucket, "zeta", "1")
			}

			err := c.DeleteKey(t.Context(), bucket, tt.key)
			if tt.wantErr {
				require.Error(t, err, "expected error")
				return
			}
			require.NoError(t, err, "cannot delete key")
		})
	}
}

// ---------------------------------------------------------------------
// KeyValue
// ---------------------------------------------------------------------

func TestKeyValue(t *testing.T) {
	t.Parallel()
	url := startJetStreamServer(t)
	c := newTestClient(t, url)

	t.Run("returns current value", func(t *testing.T) {
		bucket := uniqueBucketName(t, "config")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")
		seedKV(t, url, bucket, "greeting", "hello")

		entry, err := c.KeyValue(t.Context(), bucket, "greeting")
		require.NoError(t, err, "cannot get KV entry")
		assert.Equal(t, "greeting", entry.Key(), "key mismatch")
		assert.Equal(t, "hello", string(entry.Value()), "value mismatch")
	})

	t.Run("returns latest revision after overwrite", func(t *testing.T) {
		bucket := uniqueBucketName(t, "config")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")
		seedKV(t, url, bucket, "greeting", "hello")
		seedKV(t, url, bucket, "greeting", "hello v2")

		entry, err := c.KeyValue(t.Context(), bucket, "greeting")
		require.NoError(t, err, "cannot get KV entry")
		assert.Equal(t, "hello v2", string(entry.Value()), "value mismatch")
	})

	t.Run("missing key fails", func(t *testing.T) {
		bucket := uniqueBucketName(t, "config")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")

		entry, err := c.KeyValue(t.Context(), bucket, "missing")
		require.Error(t, err, "expected error on missing key")
		assert.Nil(t, entry, "expected nil entry on error")
	})

	t.Run("non-existent bucket fails", func(t *testing.T) {
		bucket := uniqueBucketName(t, "does-not-exist")
		entry, err := c.KeyValue(t.Context(), bucket, "key")
		require.Error(t, err, "expected error on non-existent bucket")
		assert.Nil(t, entry, "expected nil entry on error")
	})
}

// ---------------------------------------------------------------------
// CreateKeyValue
// ---------------------------------------------------------------------

func TestCreateKeyValue(t *testing.T) {
	t.Parallel()
	url := startJetStreamServer(t)
	c := newTestClient(t, url)

	t.Run("success create Bucket", func(t *testing.T) {
		bucket := uniqueBucketName(t, "config")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot open bucket")

		err = c.CreateKeyValue(t.Context(), bucket, "new.key", "test Value")
		require.NoError(t, err, "cannot create keyvalue")

		keyEntry, err := c.KeyValue(t.Context(), bucket, "new.key")
		require.NoError(t, err, "cannot get KV entry")
		assert.Equal(t, "new.key", keyEntry.Key(), "key mismatch")
		assert.Equal(t, "test Value", string(keyEntry.Value()), "value mismatch")
	})

	t.Run("fail create KeyValue", func(t *testing.T) {
		bucket := uniqueBucketName(t, "config")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot open bucket")

		err = c.CreateKeyValue(t.Context(), bucket, "wrong key", "test Value")
		require.Error(t, err, "expected error on wrong key")
	})

	t.Run("fail open Bucket", func(t *testing.T) {
		err := c.CreateKeyValue(t.Context(), "non-existent bucket", "some key", "test Value")
		require.Error(t, err, "cannot open bucket")
	})
}

// ---------------------------------------------------------------------
// BucketStatus
// ---------------------------------------------------------------------

func TestBucketStatus(t *testing.T) {
	t.Parallel()
	url := startJetStreamServer(t)
	c := newTestClient(t, url)

	t.Run("success status", func(t *testing.T) {
		bucket := uniqueBucketName(t, "orders")
		err := c.CreateBucket(t.Context(), bucket)
		require.NoError(t, err, "cannot create bucket")
		seedKV(t, url, bucket, "a", "1")
		seedKV(t, url, bucket, "b", "22")

		status, err := c.BucketStatus(t.Context(), bucket)
		require.NoError(t, err, "cannot get KV status")
		assert.Equal(t, bucket, status.Bucket(), "bucket name mismatch")
		assert.Equal(t, 2, int(status.Values()), "unexpected number of KV values")
	})
	t.Run("fail get status on non-existent KV", func(t *testing.T) {
		bucket := "non-existent KV"
		status, err := c.BucketStatus(t.Context(), bucket)
		require.Error(t, err, "expected error on non-existent KV")
		assert.Nil(t, status, "expected nil status on error")
	})
}
