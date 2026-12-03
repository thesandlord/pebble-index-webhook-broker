package broker

import (
	"context"
	"testing"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/event"
)

type stubHandler struct {
	name     string
	phrases  []string
	received []event.Recording
}

func (s *stubHandler) Name() string             { return s.name }
func (s *stubHandler) TriggerPhrases() []string { return s.phrases }
func (s *stubHandler) Handle(_ context.Context, rec event.Recording) error {
	s.received = append(s.received, rec)
	return nil
}

type catchAllHandler struct {
	name     string
	received []event.Recording
}

func (s *catchAllHandler) Name() string { return s.name }
func (s *catchAllHandler) Handle(_ context.Context, rec event.Recording) error {
	s.received = append(s.received, rec)
	return nil
}

func TestPublishPhraseRouting(t *testing.T) {
	muse := &stubHandler{name: "muse", phrases: []string{"muse", "hey muse"}}
	all := &catchAllHandler{name: "console"}
	b := New(nil, muse, all)

	cases := []struct {
		transcript string
		wantMuse   bool
	}{
		{"Hey Muse, remind me to call mom", true},
		{"MUSE", true},
		{"hey muse!", true},
		{"amusement park was fun", false},
		{"just thinking out loud", false},
		{"", false},
	}

	for _, tc := range cases {
		muse.received = nil
		all.received = nil
		b.Publish(context.Background(), event.Recording{ID: "test", Transcript: tc.transcript})
		if got := len(muse.received) > 0; got != tc.wantMuse {
			t.Errorf("transcript %q: muse received=%v, want %v", tc.transcript, got, tc.wantMuse)
		}
		if len(all.received) != 1 {
			t.Errorf("transcript %q: catch-all received %d events, want 1", tc.transcript, len(all.received))
		}
	}
}

func TestPublishEmptyPhrasesReceivesAll(t *testing.T) {
	h := &stubHandler{name: "plain", phrases: nil}
	b := New(nil, h)
	b.Publish(context.Background(), event.Recording{ID: "test", Transcript: "anything"})
	if len(h.received) != 1 {
		t.Errorf("handler with no phrases received %d events, want 1", len(h.received))
	}
}
