package natsclient

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

const timeout = 5 * time.Second

// newWatchFixture: сервер, пустой бакет "test-bucket" и клиент.
func newWatchFixture(t *testing.T) (*Client, context.Context) {
	t.Helper()
	c := NewNatsClient(t)
	err := c.CreateBucket(t.Context(), "test-bucket")
	require.NoError(t, err, "expected create bucket")
	ctx, cancel := context.WithTimeout(t.Context(), 4*timeout)
	t.Cleanup(cancel)
	return c, ctx
}

func recv(t *testing.T, ch <-chan jetstream.KeyValueEntry) jetstream.KeyValueEntry {
	t.Helper()
	select {
	case e, ok := <-ch:
		if !ok {
			t.Fatal("канал неожиданно закрыт")
		}
		return e
	case <-time.After(timeout):
		t.Fatal("таймаут ожидания события")
		return nil
	}
}

// waitClosed вычитывает остаток и ждёт закрытия канала.
func waitClosed(t *testing.T, ch <-chan jetstream.KeyValueEntry) {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("канал не закрылся")
		}
	}
}

func check(t *testing.T, e jetstream.KeyValueEntry, key, value string, op jetstream.KeyValueOp) {
	t.Helper()
	if e == nil {
		t.Fatalf("получен nil вместо события по ключу %q", key)
	}
	if e.Key() != key || string(e.Value()) != value || e.Operation() != op {
		t.Fatalf("получено %s=%q (%v), ожидалось %s=%q (%v)",
			e.Key(), e.Value(), e.Operation(), key, value, op)
	}
}

func TestWatchBucket_SnapshotThenUpdates(t *testing.T) {
	c, ctx := newWatchFixture(t)
	seedKeyValue(t, c, "test-bucket", "a", "old")
	seedKeyValue(t, c, "test-bucket", "a", "1")
	seedKeyValue(t, c, "test-bucket", "b", "2")

	ch, err := c.WatchBucket(ctx, "test-bucket")
	if err != nil {
		t.Fatal(err)
	}
	// В снимке только последние значения ключей.
	check(t, recv(t, ch), "a", "1", jetstream.KeyValuePut)
	check(t, recv(t, ch), "b", "2", jetstream.KeyValuePut)
	if e := recv(t, ch); e != nil {
		t.Fatalf("ожидался nil после снимка, получен ключ %q", e.Key())
	}

	seedKeyValue(t, c, "test-bucket", "c", "3")
	check(t, recv(t, ch), "c", "3", jetstream.KeyValuePut)

	kv, err := c.js.KeyValue(ctx, "test-bucket")
	if err != nil {
		t.Fatal(err)
	}
	if err := kv.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	check(t, recv(t, ch), "a", "", jetstream.KeyValueDelete)
}

func TestWatchBucket_EmptyBucket(t *testing.T) {
	c, ctx := newWatchFixture(t)
	ch, err := c.WatchBucket(ctx, "test-bucket")
	if err != nil {
		t.Fatal(err)
	}
	if e := recv(t, ch); e != nil {
		t.Fatalf("ожидался nil, получен ключ %q", e.Key())
	}
}

func TestWatchBucket_BucketNotFound(t *testing.T) {
	c, ctx := newWatchFixture(t)
	ch, err := c.WatchBucket(ctx, "missing")
	if !errors.Is(err, jetstream.ErrBucketNotFound) {
		t.Fatalf("err = %v, ожидалась ErrBucketNotFound", err)
	}
	if ch != nil {
		t.Fatal("при ошибке канал должен быть nil")
	}
}

type fakeKV struct {
	jetstream.KeyValue
	w   jetstream.KeyWatcher
	err error
}

func (f fakeKV) WatchAll(context.Context, ...jetstream.WatchOpt) (jetstream.KeyWatcher, error) {
	return f.w, f.err
}

type fakeWatcher struct {
	jetstream.KeyWatcher
	updates chan jetstream.KeyValueEntry
	stopped chan struct{}
}

func newFakeWatcher() *fakeWatcher {
	return &fakeWatcher{
		updates: make(chan jetstream.KeyValueEntry),
		stopped: make(chan struct{}),
	}
}

func (w *fakeWatcher) Updates() <-chan jetstream.KeyValueEntry { return w.updates }
func (w *fakeWatcher) Stop() error                             { close(w.stopped); return nil }

func TestWatchBucket_WatchError(t *testing.T) {
	want := errors.New("boom")
	c := &Client{js: &fakeJS{kv: fakeKV{err: want}}}
	ch, err := c.WatchBucket(context.Background(), "test-bucket")
	if !errors.Is(err, want) || ch != nil {
		t.Fatalf("ch = %v, err = %v", ch, err)
	}
}

func TestWatchBucket_Shutdown(t *testing.T) {
	tests := map[string]func(*testing.T, *fakeWatcher, context.CancelFunc){
		"отмена в простое": func(_ *testing.T, _ *fakeWatcher, cancel context.CancelFunc) {
			cancel()
		},
		"отмена при заблокированной отправке": func(t *testing.T, w *fakeWatcher, cancel context.CancelFunc) {
			// Горутина забрала событие, а из out никто не читает.
			select {
			case w.updates <- nil:
			case <-time.After(timeout):
				t.Fatal("событие не забрали")
			}
			cancel()
		},
		"watcher закрыл канал": func(_ *testing.T, w *fakeWatcher, _ context.CancelFunc) {
			close(w.updates)
		},
	}

	for name, trigger := range tests {
		t.Run(name, func(t *testing.T) {
			w := newFakeWatcher()
			c := &Client{js: &fakeJS{kv: fakeKV{w: w}}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			ch, err := c.WatchBucket(ctx, "test-bucket")
			if err != nil {
				t.Fatal(err)
			}
			trigger(t, w, cancel)

			// Сначала ждём Stop, не читая out: так проверяется,
			// что горутина не зависает на отправке.
			select {
			case <-w.stopped:
			case <-time.After(timeout):
				t.Fatal("Stop не вызван")
			}
			waitClosed(t, ch)
		})
	}
}
