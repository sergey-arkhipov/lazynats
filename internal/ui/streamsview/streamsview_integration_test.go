package streamsview

import (
	"testing"

	"lazynats/internal/natsclient"
	"lazynats/internal/ui/theme"
)

// ---------------------------------------------------------------------
// Integration tests
// ---------------------------------------------------------------------

func TestLoadStreamsCmd_Integration(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	natsclient.PrepareStream(t, client, "stream-a", "sa.>", nil)
	natsclient.PrepareStream(t, client, "stream-b", "sb.>", nil)

	m := New(client, theme.Default())

	msg := m.loadStreamsCmd()()

	loaded, ok := msg.(streamsLoadedMsg)
	if !ok {
		t.Fatalf("expected streamsLoadedMsg, got %T", msg)
	}
	if loaded.err != nil {
		t.Fatalf("unexpected error: %v", loaded.err)
	}
	if len(loaded.items) != 2 {
		t.Fatalf("expected 2 streams, got %d", len(loaded.items))
	}

	names := make(map[string]bool, len(loaded.items))
	for _, s := range loaded.items {
		names[s.Name] = true
	}
	if !names["stream-a"] || !names["stream-b"] {
		t.Errorf("expected stream-a and stream-b, got %+v", loaded.items)
	}
}

func TestLoadMessagesCmd_Integration(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	natsclient.PrepareStream(t, client, "orders", "orders.>", [][]byte{
		[]byte(`{"id":1}`),
		[]byte(`{"id":2}`),
	})

	m := New(client, theme.Default())

	msg := m.loadMessagesCmd("orders", "orders.>")()

	loaded, ok := msg.(messagesLoadedMsg)
	if !ok {
		t.Fatalf("expected messagesLoadedMsg, got %T", msg)
	}
	if loaded.err != nil {
		t.Fatalf("unexpected error: %v", loaded.err)
	}
	if loaded.stream != "orders" {
		t.Errorf("stream = %q, want %q", loaded.stream, "orders")
	}
	if loaded.subject != "orders.>" {
		t.Errorf("subject = %q, want %q", loaded.subject, "orders.>")
	}
	if len(loaded.items) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(loaded.items))
	}
}

func TestLoadStreamInfoCmd_Integration(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	natsclient.PrepareStream(t, client, "metrics", "metrics.>", nil)

	m := New(client, theme.Default())

	msg := m.loadStreamInfoCmd("metrics")()

	loaded, ok := msg.(streamInfoLoadedMsg)
	if !ok {
		t.Fatalf("expected streamInfoLoadedMsg, got %T", msg)
	}
	if loaded.err != nil {
		t.Fatalf("unexpected error: %v", loaded.err)
	}
	if loaded.name != "metrics" {
		t.Errorf("name = %q, want %q", loaded.name, "metrics")
	}
	if loaded.info == nil {
		t.Fatal("expected non-nil info")
	}
	if loaded.info.Config.Name != "metrics" {
		t.Errorf("info.Config.Name = %q, want %q", loaded.info.Config.Name, "metrics")
	}
}

// ---------------------------------------------------------------------
// Tests for errors
// // ---------------------------------------------------------------------

func TestLoadMessagesCmd_StreamNotFound(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	m := New(client, theme.Default())

	msg := m.loadMessagesCmd("ghost", "ghost.>")()

	loaded, ok := msg.(messagesLoadedMsg)
	if !ok {
		t.Fatalf("expected messagesLoadedMsg, got %T", msg)
	}
	if loaded.err == nil {
		t.Error("expected error for non-existent stream")
	}
}

func TestLoadStreamInfoCmd_StreamNotFound(t *testing.T) {
	client := natsclient.NewNatsClient(t)
	m := New(client, theme.Default())

	msg := m.loadStreamInfoCmd("ghost")()

	loaded, ok := msg.(streamInfoLoadedMsg)
	if !ok {
		t.Fatalf("expected streamInfoLoadedMsg, got %T", msg)
	}
	if loaded.err == nil {
		t.Error("expected error for non-existent stream")
	}
}
