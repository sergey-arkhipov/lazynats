package natsclient

import (
	"context"
	"errors"
	"testing"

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
