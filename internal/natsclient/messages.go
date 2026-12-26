package natsclient

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

// Message from streams
type Message struct {
	Sequence  uint64
	Subject   string
	Timestamp time.Time
	Data      []byte
}

// FetchLastMessages retrieves up to limit recent stream messages matching
// subjectFilter (literal subject or wildcard pattern).
//
// Strategy:
//   - No filter: we can compute the tail offset directly from stream metadata
//     and read it in one shot.
//   - With filter: stream metadata doesn't tell us where the last matching
//     message is, so we read the filtered range in batches and keep the tail.
//   - WorkQueue: we must not create a consumer without acks (it would block
//     messages for other services), so we read directly via GetMsg.
func (c *Client) FetchLastMessages(ctx context.Context, streamName, subjectFilter string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 50
	}

	stream, err := c.js.Stream(ctx, streamName)
	if err != nil {
		return nil, fmt.Errorf("get stream %q: %w", streamName, err)
	}

	info, err := stream.Info(ctx)
	if err != nil {
		return nil, fmt.Errorf("info of stream %q: %w", streamName, err)
	}
	if info.State.Msgs == 0 {
		return nil, nil
	}

	// Without a filter we can start right at the tail.
	// With a filter we must start at FirstSeq: stream metadata reflects
	// all subjects, not the filtered subset.
	startSeq := info.State.FirstSeq
	if subjectFilter == "" && info.State.LastSeq >= uint64(limit) {
		startSeq = max(startSeq, info.State.LastSeq-uint64(limit)+1)
	}

	var messages []Message
	if info.Config.Retention == jetstream.WorkQueuePolicy {
		messages, err = readDirect(ctx, stream, startSeq, info.State.LastSeq, subjectFilter)
	} else {
		messages, err = readViaConsumer(ctx, stream, startSeq, info.State.LastSeq, subjectFilter, limit)
	}
	if err != nil {
		return nil, err
	}

	sortNewestFirst(messages)
	if len(messages) > limit {
		messages = messages[:limit]
	}
	return messages, nil
}

// readDirect reads [startSeq, lastSeq] via GetMsg, skipping gaps.
// Used for WorkQueue streams where a consumer without acks would block messages.
func readDirect(ctx context.Context, stream jetstream.Stream, startSeq, lastSeq uint64, subjectFilter string) ([]Message, error) {
	if subjectFilter == "" {
		subjectFilter = ">" // lets the server skip gaps in one request
	}

	var messages []Message
	for seq := max(startSeq, 1); seq <= lastSeq; {
		raw, err := stream.GetMsg(ctx, seq, jetstream.WithGetMsgSubject(subjectFilter))
		if errors.Is(err, jetstream.ErrMsgNotFound) {
			break // nothing at or after seq
		}
		if err != nil {
			return messages, fmt.Errorf("get msg from seq %d: %w", seq, err)
		}
		if raw.Sequence > lastSeq {
			break
		}

		messages = append(messages, Message{
			Sequence:  raw.Sequence,
			Subject:   raw.Subject,
			Timestamp: raw.Time,
			Data:      raw.Data,
		})
		seq = raw.Sequence + 1
	}
	return messages, nil
}

// readViaConsumer reads messages through an ephemeral AckNone consumer.
// Without a filter, one FetchNoWait(limit) from the tail is enough.
// With a filter, we don't know where the last matching message is, so we
// read in batches of `limit` until the stream is exhausted, keeping only
// the last two batches — that's guaranteed to cover the last `limit` messages.
func readViaConsumer(ctx context.Context, stream jetstream.Stream, startSeq, lastSeq uint64, subjectFilter string, limit int) ([]Message, error) {
	cons, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		FilterSubject:     subjectFilter,
		DeliverPolicy:     jetstream.DeliverByStartSequencePolicy,
		OptStartSeq:       startSeq,
		AckPolicy:         jetstream.AckNonePolicy,
		InactiveThreshold: 2 * time.Minute,
	})
	if err != nil {
		return nil, fmt.Errorf("create ephemeral consumer for %q: %w", subjectFilter, err)
	}
	defer func() {
		_ = stream.DeleteConsumer(context.Background(), cons.CachedInfo().Name)
	}()

	// No filter: startSeq is already at the tail, one batch is enough.
	if subjectFilter == "" {
		batch, err := cons.FetchNoWait(limit)
		if err != nil {
			return nil, fmt.Errorf("fetch messages for %q: %w", subjectFilter, err)
		}
		msgs, err := collectBatch(batch)
		if err != nil {
			return msgs, fmt.Errorf("read batch for %q: %w", subjectFilter, err)
		}
		return msgs, nil
	}

	// With filter: read until a short batch (end of stream), keeping the
	// previous and current batches. A short batch means we've reached the end.
	var prevBatch, lastBatch []Message
	var lastRead uint64
	for {
		batch, err := cons.FetchNoWait(limit)
		if err != nil {
			return nil, fmt.Errorf("fetch messages for %q: %w", subjectFilter, err)
		}
		msgs, err := collectBatch(batch)
		if err != nil {
			return msgs, fmt.Errorf("read batch for %q: %w", subjectFilter, err)
		}
		if len(msgs) == 0 {
			break
		}
		if last := msgs[len(msgs)-1].Sequence; last > lastRead {
			lastRead = last
		}
		prevBatch = lastBatch
		lastBatch = msgs
		if lastRead >= lastSeq {
			break
		}
	}

	return append(prevBatch, lastBatch...), nil
}

// collectBatch drains a batch into []Message, skipping messages without metadata.
func collectBatch(batch jetstream.MessageBatch) ([]Message, error) {
	var msgs []Message
	for msg := range batch.Messages() {
		meta, err := msg.Metadata()
		if err != nil {
			continue
		}
		msgs = append(msgs, Message{
			Sequence:  meta.Sequence.Stream,
			Subject:   msg.Subject(),
			Timestamp: meta.Timestamp,
			Data:      msg.Data(),
		})
	}
	return msgs, batch.Error()
}

func sortNewestFirst(msgs []Message) {
	sort.Slice(msgs, func(i, j int) bool {
		return msgs[i].Timestamp.After(msgs[j].Timestamp)
	})
}
