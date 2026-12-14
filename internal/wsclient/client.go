package wsclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ashishk1331/seline-agent/internal/config"
	"github.com/ashishk1331/seline-agent/internal/llm"
	"github.com/ashishk1331/seline-agent/internal/logging"
	"github.com/ashishk1331/seline-agent/internal/status"
)

type message struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type Client struct {
	cfg    *config.Config
	agent  *llm.Agent
	status *status.Status

	mu       sync.Mutex
	conn     *websocket.Conn
	handleMu sync.Mutex
}

func New(cfg *config.Config, agent *llm.Agent, st *status.Status) *Client {
	c := &Client{cfg: cfg, agent: agent, status: st}
	st.SetSender(c.writeFrame)
	return c
}

func (c *Client) Run(ctx context.Context) error {
	backoff := time.Second
	const maxBackoff = 30 * time.Second

	for {
		if ctx.Err() != nil {
			return nil
		}

		err := c.serve(ctx)
		if ctx.Err() != nil {
			return nil
		}

		logging.Log.Warn("router ws connection lost, reconnecting", "err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (c *Client) serve(ctx context.Context) error {
	tlsConfig, err := c.tlsConfig()
	if err != nil {
		return err
	}

	dialer := websocket.Dialer{TLSClientConfig: tlsConfig, HandshakeTimeout: 10 * time.Second}
	conn, _, err := dialer.DialContext(ctx, c.cfg.RouterWSURL, nil)
	if err != nil {
		return fmt.Errorf("dial router ws: %w", err)
	}

	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()

	defer func() {
		_ = conn.Close()
		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.mu.Unlock()
	}()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	logging.Log.Info("connected to router ws", "url", c.cfg.RouterWSURL)

	debouncer := NewDebouncer(c.cfg, ctx)

	msgs := make(chan string, 16)
	readErr := make(chan error, 1)
	go func() {
		defer close(msgs)
		for {
			var msg message
			if err := conn.ReadJSON(&msg); err != nil {
				readErr <- fmt.Errorf("read: %w", err)
				return
			}
			if msg.Type != "text" {
				continue
			}
			select {
			case msgs <- msg.Text:
			case <-ctx.Done():
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case text, ok := <-msgs:
			if !ok {
				return <-readErr
			}
			debouncer.Add(text, func(dispatchCtx context.Context, combined string) {
				c.handle(dispatchCtx, combined)
			})
		}
	}
}

func (c *Client) handle(ctx context.Context, text string) {
	c.handleMu.Lock()
	defer c.handleMu.Unlock()

	c.status.Start(ctx)

	reply, err := c.agent.Complete(ctx, &text)
	if err != nil {
		logging.Log.Error("agent completion failed", "err", err)
		c.status.Finish(ctx, "Sorry — I hit an error handling that. Please try again.")
		return
	}
	c.status.Finish(ctx, reply)
}

func (c *Client) writeFrame(frameType string, text string) {
	c.write(message{Type: frameType, Text: text})
}

func (c *Client) write(msg message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return
	}
	if err := c.conn.WriteJSON(msg); err != nil {
		logging.Log.Error("write to router ws failed", "err", err)
	}
}

func (c *Client) tlsConfig() (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}

	if c.cfg.RouterWSCertFile != "" || c.cfg.RouterWSKeyFile != "" {
		cert, err := tls.LoadX509KeyPair(c.cfg.RouterWSCertFile, c.cfg.RouterWSKeyFile)
		if err != nil {
			return nil, fmt.Errorf("load client cert: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}

	if c.cfg.RouterWSCAFile != "" {
		pem, err := os.ReadFile(c.cfg.RouterWSCAFile)
		if err != nil {
			return nil, fmt.Errorf("read ca file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("parse ca file %s", c.cfg.RouterWSCAFile)
		}
		cfg.RootCAs = pool
	}

	return cfg, nil
}
