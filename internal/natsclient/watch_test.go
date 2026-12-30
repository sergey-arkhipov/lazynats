package natsclient

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go/jetstream"
)

const timeout = 5 * time.Second

// startWatchServer поднимает встроенный NATS с JetStream и возвращает его URL.
func startWatchServer(t *testing.T) string {
	t.Helper()
	srv, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: -1, JetStream: true, StoreDir: t.TempDir(),
		NoLog: true, NoSigs: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	go srv.Start()
	t.Cleanup(func() { srv.Shutdown(); srv.WaitForShutdown() })
	if !srv.ReadyForConnections(timeout) {
		t.Fatal("сервер не запустился")
	}
	return srv.ClientURL()
}

// newWatchFixture: сервер, пустой бакет "cfg" и клиент.
func newWatchFixture(t *testing.T) (*Client, string, context.Context) {
	t.Helper()
	url := startWatchServer(t)
	createBucketWithConfig(t, url, jetstream.KeyValueConfig{Bucket: "cfg"})
	ctx, cancel := context.WithTimeout(context.Background(), 4*timeout)
	t.Cleanup(cancel)
	return newTestClient(t, url), url, ctx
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
	c, url, ctx := newWatchFixture(t)
	seedKV(t, url, "cfg", "a", "old")
	seedKV(t, url, "cfg", "a", "1")
	seedKV(t, url, "cfg", "b", "2")

	ch, err := c.WatchBucket(ctx, "cfg")
	if err != nil {
		t.Fatal(err)
	}
	// В снимке только последние значения ключей.
	check(t, recv(t, ch), "a", "1", jetstream.KeyValuePut)
	check(t, recv(t, ch), "b", "2", jetstream.KeyValuePut)
	if e := recv(t, ch); e != nil {
		t.Fatalf("ожидался nil после снимка, получен ключ %q", e.Key())
	}

	seedKV(t, url, "cfg", "c", "3")
	check(t, recv(t, ch), "c", "3", jetstream.KeyValuePut)

	kv, err := c.js.KeyValue(ctx, "cfg")
	if err != nil {
		t.Fatal(err)
	}
	if err := kv.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	check(t, recv(t, ch), "a", "", jetstream.KeyValueDelete)
}

func TestWatchBucket_EmptyBucket(t *testing.T) {
	c, _, ctx := newWatchFixture(t)
	ch, err := c.WatchBucket(ctx, "cfg")
	if err != nil {
		t.Fatal(err)
	}
	if e := recv(t, ch); e != nil {
		t.Fatalf("ожидался nil, получен ключ %q", e.Key())
	}
}

func TestWatchBucket_BucketNotFound(t *testing.T) {
	c, _, ctx := newWatchFixture(t)
	ch, err := c.WatchBucket(ctx, "missing")
	if !errors.Is(err, jetstream.ErrBucketNotFound) {
		t.Fatalf("err = %v, ожидалась ErrBucketNotFound", err)
	}
	if ch != nil {
		t.Fatal("при ошибке канал должен быть nil")
	}
}

// KeyValue дополняет общий fakeJS из хелперов.
func (f fakeJS) KeyValue(context.Context, string) (jetstream.KeyValue, error) { return f.kv, nil }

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
	ch, err := c.WatchBucket(context.Background(), "cfg")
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

			ch, err := c.WatchBucket(ctx, "cfg")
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
