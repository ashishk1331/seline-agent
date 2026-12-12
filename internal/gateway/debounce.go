package gateway

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot/models"

	"github.com/ashishk1331/seline-agent/internal/config"
)

type ProcessFunc func(ctx context.Context, update *models.Update, text string)

type Debouncer struct {
	delay    time.Duration
	jitter   time.Duration
	maxDelay time.Duration
	parent   context.Context

	mu      sync.Mutex
	texts   []string
	counter int
	cancel  context.CancelFunc
}

func NewDebouncer(cfg *config.Config, parent context.Context) *Debouncer {
	secs := func(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }
	return &Debouncer{
		delay:    secs(cfg.MessageDebounceDelay),
		jitter:   secs(cfg.MessageDebounceJitter),
		maxDelay: secs(cfg.MessageDebounceMaxDelay),
		parent:   parent,
	}
}

func (d *Debouncer) Add(update *models.Update, processor ProcessFunc) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if update.Message != nil && update.Message.Text != "" {
		d.texts = append(d.texts, update.Message.Text)
	}

	if d.cancel != nil {
		d.cancel()
		d.counter++
	}

	ctx, cancel := context.WithCancel(d.parent)
	d.cancel = cancel
	go d.dispatch(ctx, update, processor)
}

func (d *Debouncer) calculateDelay() time.Duration {
	d.mu.Lock()
	delay := d.delay + time.Duration(d.counter)*d.jitter
	d.mu.Unlock()
	if delay > d.maxDelay {
		return d.maxDelay
	}
	return delay
}

func (d *Debouncer) dispatch(ctx context.Context, update *models.Update, processor ProcessFunc) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(d.calculateDelay()):
	}

	d.mu.Lock()
	combined := strings.Join(d.texts, "\n")
	d.texts = nil
	d.counter = 0
	d.cancel = nil
	d.mu.Unlock()

	processor(ctx, update, combined)
}
