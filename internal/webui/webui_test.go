package webui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/broker"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/clients/console"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/clients/filestore"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/event"
)

func TestDashboardAPIs(t *testing.T) {
	store, err := filestore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := event.Recording{
		ID:         "cccc3333cccc3333cccc3333cccc3333",
		ReceivedAt: time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC),
		RecordedAt: time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC),
		Client:     "ring",
		Trigger:    "single-click-hold",
		Transcript: "hello dashboard",
		Audio:      []byte("m4a"),
		AudioMeta:  event.AudioMeta{Present: true, SizeBytes: 3},
	}
	if err := store.Handle(context.Background(), rec); err != nil {
		t.Fatal(err)
	}

	b := broker.New(nil, console.NewLogger(nil), store)
	mux := http.NewServeMux()
	New(b, store, nil).Register(mux)

	t.Run("index", func(t *testing.T) {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status %d", rr.Code)
		}
		if ct := rr.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Fatalf("content-type %q", ct)
		}
		if len(rr.Body.Bytes()) == 0 {
			t.Fatal("empty html")
		}
	})

	t.Run("clients", func(t *testing.T) {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/clients", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status %d", rr.Code)
		}
		var body struct {
			Clients []broker.Client `json:"clients"`
		}
		if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Clients) != 2 {
			t.Fatalf("clients = %#v", body.Clients)
		}
	})

	t.Run("events", func(t *testing.T) {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/events", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status %d", rr.Code)
		}
		var body struct {
			Events []filestore.Event `json:"events"`
		}
		if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Events) != 1 || body.Events[0].Transcript != "hello dashboard" {
			t.Fatalf("events = %#v", body.Events)
		}
	})

	t.Run("audio", func(t *testing.T) {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/events/"+rec.ID+"/audio", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status %d", rr.Code)
		}
		got, _ := io.ReadAll(rr.Body)
		if string(got) != "m4a" {
			t.Fatalf("audio body %q", got)
		}
	})

	t.Run("audio missing", func(t *testing.T) {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/events/deadbeefdeadbeef/audio", nil))
		if rr.Code != http.StatusNotFound {
			t.Fatalf("status %d", rr.Code)
		}
	})
}
