// Package natsclient — connect to nats server and return Client for UI
package natsclient

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Client for app
type Client struct {
	nc *nats.Conn
	js jetstream.JetStream
}

// Options holds NATS connection parameters.
type Options struct {
	URL        string
	JWT        string
	ConfigPath string
}

// Connect to nats server
func Connect(ctx context.Context, o Options) (*Client, error) {
	opts := []nats.Option{
		nats.Name("lazynats"),
		nats.Timeout(10 * time.Second),
		nats.MaxReconnects(3),
	}
	if o.JWT != "" {
		opts = append(opts, nats.Token(o.JWT))
	}

	nc, err := nats.Connect(o.URL, opts...)
	if err != nil {
		return nil, fmt.Errorf("connect to nats %q: %w", RedactURL(o.URL), err)
	}

	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("init jetstream: %w", err)
	}

	c := &Client{nc: nc, js: js}

	// Check JetStream enabled?
	if _, err := js.AccountInfo(ctx); err != nil {
		nc.Close()
		return nil, fmt.Errorf("jetstream account info: %w", err)
	}

	return c, nil
}

// Close connection
func (c *Client) Close() {
	if c.nc != nil {
		c.nc.Close()
	}
}

// Status connection (for statusbar)
func (c *Client) Status() nats.Status {
	if c.nc == nil {
		return nats.CLOSED
	}
	return c.nc.Status()
}

// ConnectedURL - current server URL
func (c *Client) ConnectedURL() string {
	if c.nc == nil {
		return ""
	}
	return RedactURL(c.nc.ConnectedUrl())
}

// RedactURL hides credentials in a NATS URL (or comma-separated list of URLs)
// so it can be shown on screen.
func RedactURL(raw string) string {
	parts := strings.Split(raw, ",")
	for i, p := range parts {
		at := strings.LastIndex(p, "@")
		if at < 0 {
			continue
		}
		start := 0
		if s := strings.Index(p, "://"); s >= 0 && s < at {
			start = s + len("://")
		}
		parts[i] = p[:start] + "xxxxx" + p[at:]
	}
	return strings.Join(parts, ",")
}
