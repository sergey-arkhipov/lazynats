package bucketsview

import (
	"testing"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/theme"
)

// ---------------------------------------------------------------------
// Integration tests
// ---------------------------------------------------------------------

func TestLoadBucketsCmd_Integration(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	natsclient.PrepareBucket(t, client, "bucket-a", "", nil)
	natsclient.PrepareBucket(t, client, "bucket-b", "", nil)

	m := New(client, theme.Default())

	msg := m.loadBucketsCmd()()

	loaded, ok := msg.(bucketsLoadedMsg)
	if !ok {
		t.Fatalf("expected bucketsLoadedMsg, got %T", msg)
	}
	if loaded.err != nil {
		t.Fatalf("unexpected error: %v", loaded.err)
	}
	if len(loaded.items) != 2 {
		t.Fatalf("expected 2 buckets, got %d", len(loaded.items))
	}

	names := make(map[string]bool, len(loaded.items))
	for _, b := range loaded.items {
		names[b.Name] = true
	}
	if !names["bucket-a"] || !names["bucket-b"] {
		t.Errorf("expected bucket-a and bucket-b, got %+v", loaded.items)
	}
}

func TestLoadKeysCmd_Integration(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	natsclient.PrepareBucket(t, client, "test-bucket", "key-1", []byte("v1"))
	natsclient.PrepareBucket(t, client, "test-bucket", "key-2", []byte("v2"))

	m := New(client, theme.Default())

	msg := m.loadKeysCmd("test-bucket")()

	loaded, ok := msg.(keysLoadedMsg)
	if !ok {
		t.Fatalf("expected keysLoadedMsg, got %T", msg)
	}
	if loaded.err != nil {
		t.Fatalf("unexpected error: %v", loaded.err)
	}
	if loaded.bucket != "test-bucket" {
		t.Errorf("bucket = %q, want %q", loaded.bucket, "test-bucket")
	}
	if len(loaded.items) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(loaded.items))
	}

	got := make(map[string]bool, len(loaded.items))
	for _, k := range loaded.items {
		got[k] = true
	}
	if !got["key-1"] || !got["key-2"] {
		t.Errorf("expected key-1 and key-2, got %v", loaded.items)
	}
}

func TestLoadValueCmd_Integration(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	wantValue := []byte("hello-nats")
	natsclient.PrepareBucket(t, client, "val-bucket", "val-key", wantValue)

	m := New(client, theme.Default())

	msg := m.loadValueCmd("val-bucket", "val-key")()

	vmsg, ok := msg.(valueLoadedMsg)
	if !ok {
		t.Fatalf("expected valueLoadedMsg, got %T", msg)
	}
	if vmsg.err != nil {
		t.Fatalf("unexpected error: %v", vmsg.err)
	}
	if vmsg.bucket != "val-bucket" {
		t.Errorf("bucket = %q, want %q", vmsg.bucket, "val-bucket")
	}
	if vmsg.key != "val-key" {
		t.Errorf("key = %q, want %q", vmsg.key, "val-key")
	}
	if string(vmsg.entry.value) != string(wantValue) {
		t.Errorf("value = %q, want %q", vmsg.entry.value, wantValue)
	}
	if vmsg.entry.revision == 0 {
		t.Error("revision should be > 0")
	}
	if vmsg.entry.created.IsZero() {
		t.Error("created should not be zero")
	}
	if vmsg.entry.op == "" {
		t.Error("op should not be empty")
	}
}

func TestLoadBucketStatusCmd_Integration(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	natsclient.PrepareBucket(t, client, "status-bucket", "", nil)

	m := New(client, theme.Default())

	msg := m.loadBucketStatusCmd("status-bucket")()

	smsg, ok := msg.(bucketStatusLoadedMsg)
	if !ok {
		t.Fatalf("expected bucketStatusLoadedMsg, got %T", msg)
	}
	if smsg.err != nil {
		t.Fatalf("unexpected error: %v", smsg.err)
	}
	if smsg.bucket != "status-bucket" {
		t.Errorf("bucket = %q, want %q", smsg.bucket, "status-bucket")
	}
	if smsg.status == nil {
		t.Fatal("status should not be nil")
	}
	if smsg.status.Bucket() != "status-bucket" {
		t.Errorf("status.Bucket() = %q, want %q", smsg.status.Bucket(), "status-bucket")
	}
}

// ---------------------------------------------------------------------
// Test for errors
// // ---------------------------------------------------------------------

func TestLoadValueCmd_BucketNotFound(t *testing.T) {
	// do not create bucket

	client := natsclient.NewNatsClient(t)
	m := New(client, theme.Default())

	msg := m.loadValueCmd("ghost-bucket", "ghost-key")()

	vmsg, ok := msg.(valueLoadedMsg)
	if !ok {
		t.Fatalf("expected valueLoadedMsg, got %T", msg)
	}
	if vmsg.err == nil {
		t.Error("expected error for non-existent bucket")
	}
}

func TestLoadKeysCmd_BucketNotFound(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	m := New(client, theme.Default())

	msg := m.loadKeysCmd("ghost-bucket")()

	kmsg, ok := msg.(keysLoadedMsg)
	if !ok {
		t.Fatalf("expected keysLoadedMsg, got %T", msg)
	}
	if kmsg.err == nil {
		t.Error("expected error for non-existent bucket")
	}
}

func TestLoadBucketStatusCmd_BucketNotFound(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	m := New(client, theme.Default())

	msg := m.loadBucketStatusCmd("ghost-bucket")()

	smsg, ok := msg.(bucketStatusLoadedMsg)
	if !ok {
		t.Fatalf("expected bucketStatusLoadedMsg, got %T", msg)
	}
	if smsg.err == nil {
		t.Error("expected error for non-existent bucket")
	}
}
