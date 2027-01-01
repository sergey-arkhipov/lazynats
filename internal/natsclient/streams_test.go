package natsclient

import (
	"context"
	"strings"
	"testing"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListStreams(t *testing.T) {
	c := NewNatsClient(t)
	ctx := t.Context()

	// empty stream
	if err := c.CreateStream(ctx, "users", []string{"USERS.*"}); err != nil {
		t.Fatalf("create users: %v", err)
	}
	// stream with messages
	if err := c.CreateStream(ctx, "orders", []string{"ORDERS.*"}); err != nil {
		t.Fatalf("create orders: %v", err)
	}
	publishMessages(t, c, "ORDERS.created", nil)
	publishMessages(t, c, "ORDERS.paid", nil)

	// fake KV bucket
	if err := c.CreateStream(ctx, "KV_bucket", []string{"$KV.bucket.>"}); err != nil {
		t.Fatalf("create KV_bucket: %v", err)
	}

	streams, err := c.ListStreams(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if len(streams) != 2 {
		t.Fatalf("want 2 streams, got %d: %+v", len(streams), streams)
	}
	// sort by name: orders < users
	if streams[0].Name != "orders" || streams[1].Name != "users" {
		t.Errorf("want sorted [orders users], got [%s %s]", streams[0].Name, streams[1].Name)
	}

	if got := streams[0].Subjects; len(got) != 2 || got[0] != "ORDERS.created" || got[1] != "ORDERS.paid" {
		t.Errorf("orders subjects: got %v", got)
	}
	if got := streams[1].Subjects; len(got) != 0 {
		t.Errorf("users subjects: want empty, got %v", got)
	}
	if streams[0].Messages != 2 {
		t.Errorf("orders messages: want 2, got %d", streams[0].Messages)
	}
}

func TestStreamLifecycle(t *testing.T) {
	c := NewNatsClient(t)
	ctx := context.Background()

	if err := c.CreateStream(ctx, "events", []string{"events.>"}); err != nil {
		t.Fatalf("create: %v", err)
	}

	info, err := c.StreamInfo(ctx, "events")
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	if info.Config.Name != "events" {
		t.Errorf("name: want events, got %s", info.Config.Name)
	}

	if err := c.DeleteStream(ctx, "events"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := c.StreamInfo(ctx, "events"); err == nil ||
		!strings.Contains(err.Error(), `get stream "events"`) {
		t.Errorf("want wrapped get-stream error, got %v", err)
	}
}

func TestConsumerList(t *testing.T) {
	c := NewNatsClient(t)
	ctx := context.Background()

	if err := c.CreateStream(ctx, "jobs", []string{"jobs.>"}); err != nil {
		t.Fatalf("create stream: %v", err)
	}
	// create consumer
	_, err := c.js.CreateConsumer(ctx, "jobs", jetstream.ConsumerConfig{
		Durable:       "worker1",
		FilterSubject: "jobs.high",
	})
	if err != nil {
		t.Fatalf("create consumer: %v", err)
	}

	consumers, err := c.ConsumerList(ctx, "jobs")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(consumers) != 1 {
		t.Fatalf("want 1 consumer, got %d", len(consumers))
	}

	cn := consumers[0]
	if cn.Name != "worker1" {
		t.Errorf("name: want worker1, got %s", cn.Name)
	}
	if len(cn.FilterSubjects) != 1 || cn.FilterSubjects[0] != "jobs.high" {
		t.Errorf("filters: got %v", cn.FilterSubjects)
	}
	if cn.Last != nil {
		t.Errorf("last: want nil for never-delivered consumer, got %v", cn.Last)
	}

	// not existed stream with get-stream error
	if _, err := c.ConsumerList(ctx, "nope"); err == nil ||
		!strings.Contains(err.Error(), `get stream "nope"`) {
		t.Errorf("want wrapped get-stream error, got %v", err)
	}
}

func TestCreateStream(t *testing.T) {
	const name = "Test-Stream"

	tests := []struct {
		name     string
		subjects []string
		wantErr  bool
	}{
		{name: "success", subjects: []string{"custom.good.subj"}},
		{name: "bad subject", subjects: []string{"bad subj"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewNatsClient(t)
			// стрима может и не быть, поэтому ошибку игнорируем
			t.Cleanup(func() { _ = c.DeleteStream(context.Background(), name) })

			err := c.CreateStream(t.Context(), name, tt.subjects)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestDeleteStream(t *testing.T) {
	const name = "Test-Stream"

	tests := []struct {
		name    string
		exists  bool // создать стрим перед удалением
		wantErr bool
	}{
		{name: "success", exists: true},
		{name: "not found", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewNatsClient(t)
			ctx := t.Context()

			if tt.exists {
				err := c.CreateStream(ctx, name, []string{"custom.good.subj"})
				require.NoError(t, err, "prepare stream")
			}

			err := c.DeleteStream(ctx, name)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
