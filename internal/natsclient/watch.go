package natsclient

import (
	"context"
	"fmt"

	"github.com/nats-io/nats.go/jetstream"
)

// WatchBucket шлёт изменения бакета, пока не отменён ctx.
// nil в канале означает, что начальный снимок закончился.
func (c *Client) WatchBucket(ctx context.Context, bucket string) (<-chan jetstream.KeyValueEntry, error) {
	kv, err := c.js.KeyValue(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("open bucket %q: %w", bucket, err)
	}
	w, err := kv.WatchAll(ctx) // только новые: kv.WatchAll(ctx, jetstream.UpdatesOnly())
	if err != nil {
		return nil, fmt.Errorf("watch bucket %q: %w", bucket, err)
	}

	out := make(chan jetstream.KeyValueEntry)
	go func() {
		defer close(out)
		defer func() { _ = w.Stop() }()
		for {
			select {
			case <-ctx.Done():
				return
			case e, ok := <-w.Updates():
				if !ok {
					return
				}
				select {
				case out <- e:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out, nil
}
