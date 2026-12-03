package webui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	_ "embed"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/broker"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/clients/filestore"
)

//go:embed index.html
var indexHTML []byte

// UI serves the dashboard and JSON APIs on the broker's HTTP server.
type UI struct {
	broker *broker.Broker
	store  *filestore.Writer
	log    *slog.Logger
}

func New(b *broker.Broker, store *filestore.Writer, log *slog.Logger) *UI {
	if log == nil {
		log = slog.Default()
	}
	return &UI{broker: b, store: store, log: log}
}

func (u *UI) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", u.handleIndex)
	mux.HandleFunc("GET /api/clients", u.handleClients)
	mux.HandleFunc("GET /api/events", u.handleEvents)
	mux.HandleFunc("GET /api/events/{id}/audio", u.handleAudio)
}

func (u *UI) handleIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(indexHTML)
}

func (u *UI) handleClients(w http.ResponseWriter, _ *http.Request) {
	clients := []broker.Client{}
	if u.broker != nil {
		clients = u.broker.Clients()
	}
	writeJSON(w, http.StatusOK, map[string]any{"clients": clients})
}

func (u *UI) handleEvents(w http.ResponseWriter, _ *http.Request) {
	if u.store == nil {
		writeJSON(w, http.StatusOK, map[string]any{"events": []any{}})
		return
	}
	events, err := u.store.List()
	if err != nil {
		u.log.Error("list events", "err", err)
		http.Error(w, "failed to list events", http.StatusInternalServerError)
		return
	}
	if events == nil {
		events = []filestore.Event{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (u *UI) handleAudio(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if u.store == nil {
		http.NotFound(w, r)
		return
	}
	path, err := u.store.AudioPath(id)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		u.log.Error("audio path", "event_id", id, "err", err)
		http.Error(w, "failed to read audio", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "audio/mp4")
	http.ServeFile(w, r, path)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
