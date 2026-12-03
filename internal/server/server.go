package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/auth"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/broker"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/clients/filestore"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/pebble"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/webui"
)

// Server exposes the Pebble webhook ingress, dashboard, and health endpoints.
type Server struct {
	broker *broker.Broker
	store  *filestore.Writer
	token  string
	log    *slog.Logger
}

func New(b *broker.Broker, store *filestore.Writer, token string, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{broker: b, store: store, token: token, log: log}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.Handle("POST /webhook/pebble", auth.Bearer(s.token)(http.HandlerFunc(s.handlePebble)))
	webui.New(s.broker, s.store, s.log).Register(mux)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handlePebble(w http.ResponseWriter, r *http.Request) {
	receivedAt := time.Now().UTC()
	rec, err := pebble.ParseRecording(r, receivedAt)
	if err != nil {
		s.log.Warn("invalid pebble webhook", "err", err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	s.log.Info("pebble webhook accepted",
		"event_id", rec.ID,
		"has_transcript", rec.Transcript != "",
		"has_audio", rec.AudioMeta.Present,
		"audio_bytes", rec.AudioMeta.SizeBytes,
	)

	s.broker.Publish(r.Context(), rec)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":   "accepted",
		"event_id": rec.ID,
	})
}
