package natsclient

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fakes embed the jetstream interfaces and override only the methods
// used by messages.go, to produce failures a real server cannot on demand.

var errBoom = errors.New("boom")

type fakeJS struct {
	jetstream.JetStream
	stream *fakeStream
	kv     jetstream.KeyValue
}

func (f fakeJS) Stream(context.Context, string) (jetstream.Stream, error) { return f.stream, nil }

func (f fakeJS) KeyValue(context.Context, string) (jetstream.KeyValue, error) { return f.kv, nil }

type fakeStream struct {
	jetstream.Stream
	info        *jetstream.StreamInfo
	infoErr     error
	getMsg      func(seq uint64) (*jetstream.RawStreamMsg, error)
	consumer    *fakeConsumer
	consumerErr error
	deleted     bool
}

func (f *fakeStream) Info(context.Context, ...jetstream.StreamInfoOpt) (*jetstream.StreamInfo, error) {
	return f.info, f.infoErr
}

func (f *fakeStream) GetMsg(_ context.Context, seq uint64, _ ...jetstream.GetMsgOpt) (*jetstream.RawStreamMsg, error) {
	return f.getMsg(seq)
}

func (f *fakeStream) CreateOrUpdateConsumer(context.Context, jetstream.ConsumerConfig) (jetstream.Consumer, error) {
	if f.consumerErr != nil {
		return nil, f.consumerErr
	}
	return f.consumer, nil
}

func (f *fakeStream) DeleteConsumer(context.Context, string) error {
	f.deleted = true
	return nil
}

type fakeConsumer struct {
	jetstream.Consumer
	batch    fakeBatch
	fetchErr error
}

func (f *fakeConsumer) CachedInfo() *jetstream.ConsumerInfo {
	return &jetstream.ConsumerInfo{Name: "tmp"}
}

func (f *fakeConsumer) FetchNoWait(int) (jetstream.MessageBatch, error) {
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	return f.batch, nil
}

type fakeBatch struct {
	msgs []jetstream.Msg
	err  error
}

func (f fakeBatch) Messages() <-chan jetstream.Msg {
	ch := make(chan jetstream.Msg, len(f.msgs))
	for _, m := range f.msgs {
		ch <- m
	}
	close(ch)
	return ch
}

func (f fakeBatch) Error() error { return f.err }

type fakeMsg struct {
	jetstream.Msg
	seq     uint64
	metaErr error
}

func (f fakeMsg) Metadata() (*jetstream.MsgMetadata, error) {
	return &jetstream.MsgMetadata{Sequence: jetstream.SequencePair{Stream: f.seq}}, f.metaErr
}
func (f fakeMsg) Subject() string { return "a" }
func (f fakeMsg) Data() []byte    { return nil }

func streamInfo(retention jetstream.RetentionPolicy) *jetstream.StreamInfo {
	return &jetstream.StreamInfo{
		Config: jetstream.StreamConfig{Retention: retention},
		State:  jetstream.StreamState{Msgs: 3, FirstSeq: 1, LastSeq: 3},
	}
}

func TestFetchLastMessages_Errors(t *testing.T) {
	limits := streamInfo(jetstream.LimitsPolicy)
	failing := func(uint64) (*jetstream.RawStreamMsg, error) { return nil, errBoom }
	badBatch := &fakeConsumer{batch: fakeBatch{err: errBoom}}

	tests := []struct {
		name, filter, want string
		stream             *fakeStream
	}{
		{"info", "", "info of stream", &fakeStream{infoErr: errBoom}},
		{
			"direct get", "", "get msg from seq 1",
			&fakeStream{info: streamInfo(jetstream.WorkQueuePolicy), getMsg: failing},
		},
		{"create consumer", "a", "create ephemeral consumer", &fakeStream{info: limits, consumerErr: errBoom}},
		{"fetch", "", "fetch messages", &fakeStream{info: limits, consumer: &fakeConsumer{fetchErr: errBoom}}},
		{"batch", "", "read batch", &fakeStream{info: limits, consumer: badBatch}},
		{"filtered fetch", "a", "fetch messages", &fakeStream{info: limits, consumer: &fakeConsumer{fetchErr: errBoom}}},
		{"filtered batch", "a", "read batch", &fakeStream{info: limits, consumer: badBatch}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Client{js: fakeJS{stream: tt.stream}}

			msgs, err := c.FetchLastMessages(t.Context(), "s", tt.filter, 10)

			require.ErrorIs(t, err, errBoom)
			assert.Contains(t, err.Error(), tt.want)
			assert.Empty(t, msgs)
			assert.Equal(t, tt.stream.consumer != nil, tt.stream.deleted, "ephemeral consumer cleanup")
		})
	}
}

func TestReadDirectStops(t *testing.T) {
	tests := []struct {
		name string
		next func() (*jetstream.RawStreamMsg, error)
	}{
		{"no more messages", func() (*jetstream.RawStreamMsg, error) { return nil, jetstream.ErrMsgNotFound }},
		{"message published after info", func() (*jetstream.RawStreamMsg, error) {
			return &jetstream.RawStreamMsg{Sequence: 9}, nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stream := &fakeStream{getMsg: func(seq uint64) (*jetstream.RawStreamMsg, error) {
				if seq == 1 {
					return &jetstream.RawStreamMsg{Sequence: 1}, nil
				}
				return tt.next()
			}}

			msgs, err := readDirect(t.Context(), stream, 1, 3, "")

			require.NoError(t, err)
			assert.Len(t, msgs, 1)
		})
	}
}

func TestCollectBatchSkipsMessagesWithoutMetadata(t *testing.T) {
	msgs, err := collectBatch(fakeBatch{msgs: []jetstream.Msg{
		fakeMsg{seq: 1, metaErr: errBoom},
		fakeMsg{seq: 2},
	}})

	require.NoError(t, err)
	require.Len(t, msgs, 1)
	assert.Equal(t, uint64(2), msgs[0].Sequence)
}

func TestFetchLastMessages_NoFilter(t *testing.T) {
	consumer := &fakeConsumer{batch: fakeBatch{msgs: []jetstream.Msg{fakeMsg{seq: 3}}}}
	c := &Client{js: fakeJS{stream: &fakeStream{info: streamInfo(jetstream.LimitsPolicy), consumer: consumer}}}

	msgs, err := c.FetchLastMessages(t.Context(), "s", "", 2) // fewer than in the stream: read from the tail

	require.NoError(t, err)
	assert.Len(t, msgs, 1)
}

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
