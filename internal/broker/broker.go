package broker

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"sync"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/event"
)

// Handler processes a normalized recording event.
type Handler interface {
	Name() string
	Handle(ctx context.Context, rec event.Recording) error
}

// phraseMatcher is implemented by handlers that only want events whose
// transcript contains one of their trigger phrases, e.g. "muse" or
// "hey muse". A handler that doesn't implement it receives every event.
type phraseMatcher interface {
	TriggerPhrases() []string
}

// registeredHandler is a handler plus its precompiled trigger matchers.
// A nil matchers list means the handler receives every event.
type registeredHandler struct {
	h        Handler
	matchers []*regexp.Regexp
}

func compileMatchers(phrases []string) []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, p := range phrases {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		re, err := regexp.Compile(`(?i)\b` + regexp.QuoteMeta(p) + `\b`)
		if err != nil {
			continue
		}
		out = append(out, re)
	}
	return out
}

func wrapHandler(h Handler) registeredHandler {
	r := registeredHandler{h: h}
	if pm, ok := h.(phraseMatcher); ok {
		r.matchers = compileMatchers(pm.TriggerPhrases())
	}
	return r
}

// matches reports whether rec should be delivered to this handler.
func (r registeredHandler) matches(rec event.Recording) bool {
	if len(r.matchers) == 0 {
		return true
	}
	for _, re := range r.matchers {
		if re.MatchString(rec.Transcript) {
			return true
		}
	}
	return false
}

// Client is a registered in-process handler, for the dashboard.
type Client struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type describedHandler interface {
	Description() string
}

// Broker fans out events to registered in-process handlers.
type Broker struct {
	mu       sync.RWMutex
	handlers []registeredHandler
	log      *slog.Logger
}

func New(log *slog.Logger, handlers ...Handler) *Broker {
	if log == nil {
		log = slog.Default()
	}
	wrapped := make([]registeredHandler, 0, len(handlers))
	for _, h := range handlers {
		wrapped = append(wrapped, wrapHandler(h))
	}
	return &Broker{handlers: wrapped, log: log}
}

// Register adds a handler. Safe to call before serving traffic.
func (b *Broker) Register(h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers = append(b.handlers, wrapHandler(h))
}

// Clients returns the handlers currently listening for recordings.
func (b *Broker) Clients() []Client {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]Client, 0, len(b.handlers))
	for _, r := range b.handlers {
		c := Client{Name: r.h.Name()}
		if d, ok := r.h.(describedHandler); ok {
			c.Description = d.Description()
		}
		out = append(out, c)
	}
	return out
}

// Publish delivers an event to every handler whose trigger phrases match
// (or to every handler without trigger phrases), concurrently.
func (b *Broker) Publish(ctx context.Context, rec event.Recording) {
	b.mu.RLock()
	handlers := append([]registeredHandler(nil), b.handlers...)
	b.mu.RUnlock()

	if len(handlers) == 0 {
		b.log.Warn("no handlers registered; dropping event", "event_id", rec.ID)
		return
	}

	var wg sync.WaitGroup
	for _, r := range handlers {
		if !r.matches(rec) {
			b.log.Debug("handler skipped, no trigger phrase",
				"handler", r.h.Name(),
				"event_id", rec.ID,
			)
			continue
		}
		wg.Add(1)
		go func(r registeredHandler) {
			defer wg.Done()
			if err := r.h.Handle(ctx, rec); err != nil {
				b.log.Error("handler failed",
					"handler", r.h.Name(),
					"event_id", rec.ID,
					"err", err,
				)
			}
		}(r)
	}
	wg.Wait()
}
