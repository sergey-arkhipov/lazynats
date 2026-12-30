package natsclient

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

// ---------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------

func TestFetchLastMessages_LimitsPolicy(t *testing.T) {
	client := NewNatsClient(t)
	createStream(t, client, "orders", jetstream.LimitsPolicy, "orders.>")
	publishMessages(t, client, "orders.created",
		[]byte(`1`), []byte(`2`), []byte(`3`), []byte(`4`), []byte(`5`),
	)

	msgs, err := client.FetchLastMessages(context.Background(), "orders", "orders.>", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(msgs))
	}

	seqs := make([]uint64, len(msgs))
	for i, m := range msgs {
		seqs[i] = m.Sequence
	}
	want := []uint64{5, 4, 3}
	if !slices.Equal(seqs, want) {
		t.Errorf("sequences = %v, want %v", seqs, want)
	}
}

func TestFetchLastMessages_WorkQueuePolicy(t *testing.T) {
	client := NewNatsClient(t)
	createStream(t, client, "tasks", jetstream.WorkQueuePolicy, "tasks.>")
	publishMessages(t, client, "tasks.run",
		[]byte(`a`), []byte(`b`), []byte(`c`),
	)

	msgs, err := client.FetchLastMessages(context.Background(), "tasks", "tasks.>", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}

	seqs := make([]uint64, len(msgs))
	for i, m := range msgs {
		seqs[i] = m.Sequence
	}
	want := []uint64{3, 2}
	if !slices.Equal(seqs, want) {
		t.Errorf("sequences = %v, want %v", seqs, want)
	}
}

func TestFetchLastMessages_DefaultLimit(t *testing.T) {
	client := NewNatsClient(t)
	createStream(t, client, "events", jetstream.LimitsPolicy, "events.>")

	var payloads [][]byte
	for i := range 60 {
		payloads = append(payloads, fmt.Appendf(nil, "%d", i))
	}
	publishMessages(t, client, "events.all", payloads...)

	msgs, err := client.FetchLastMessages(context.Background(), "events", "events.>", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 50 {
		t.Fatalf("expected default limit 50, got %d", len(msgs))
	}
	if msgs[0].Sequence != 60 {
		t.Errorf("first sequence = %d, want 11", msgs[0].Sequence)
	}
	if msgs[49].Sequence != 11 {
		t.Errorf("last sequence = %d, want 60", msgs[49].Sequence)
	}
}

func TestFetchLastMessages_EmptyStream(t *testing.T) {
	client := NewNatsClient(t)
	createStream(t, client, "empty", jetstream.LimitsPolicy, "empty.>")

	msgs, err := client.FetchLastMessages(context.Background(), "empty", "empty.>", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("expected 0 messages for empty stream, got %d", len(msgs))
	}
}

func TestFetchLastMessages_SubjectFilterWildcard(t *testing.T) {
	client := NewNatsClient(t)
	createStream(t, client, "multi", jetstream.LimitsPolicy, "foo.>", "bar.>")
	publishMessages(t, client, "foo.a", []byte(`1`), []byte(`2`))
	publishMessages(t, client, "foo.b", []byte(`3`))
	publishMessages(t, client, "bar.a", []byte(`4`))

	msgs, err := client.FetchLastMessages(context.Background(), "multi", "foo.>", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("expected 3 messages matching foo.>, got %d", len(msgs))
	}
	for _, m := range msgs {
		if !strings.HasPrefix(m.Subject, "foo.") {
			t.Errorf("unexpected subject %q, want foo.*", m.Subject)
		}
	}
}

func TestFetchLastMessages_LimitGreaterThanTotal(t *testing.T) {
	client := NewNatsClient(t)
	createStream(t, client, "small", jetstream.LimitsPolicy, "small.>")
	publishMessages(t, client, "small.x", []byte(`1`), []byte(`2`))

	msgs, err := client.FetchLastMessages(context.Background(), "small", "small.>", 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages (limit > total), got %d", len(msgs))
	}
}

func TestFetchLastMessages_StreamNotFound(t *testing.T) {
	client := NewNatsClient(t)
	_, err := client.FetchLastMessages(context.Background(), "ghost", "ghost.>", 10)
	if err == nil {
		t.Fatal("expected error for non-existent stream")
	}
}

func TestFetchLastMessages_InterestPolicy(t *testing.T) {
	client := NewNatsClient(t)
	createStream(t, client, "interest", jetstream.InterestPolicy, "interest.>")

	// For InterestPolicy, messages are stored only if there is an active
	// consumer at the time of publication. We create a dummy durable before publishing.

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.js.Stream(ctx, "interest")
	if err != nil {
		t.Fatalf("get stream: %v", err)
	}

	_, err = stream.CreateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:       "hold",
		FilterSubject: "interest.>",
		AckPolicy:     jetstream.AckExplicitPolicy,
	})
	if err != nil {
		t.Fatalf("create dummy consumer: %v", err)
	}

	publishMessages(t, client, "interest.x", []byte(`1`), []byte(`2`), []byte(`3`))

	msgs, err := client.FetchLastMessages(context.Background(), "interest", "interest.>", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}

	seqs := make([]uint64, len(msgs))
	for i, m := range msgs {
		seqs[i] = m.Sequence
	}
	want := []uint64{3, 2}
	if !slices.Equal(seqs, want) {
		t.Errorf("sequences = %v, want %v", seqs, want)
	}
}
