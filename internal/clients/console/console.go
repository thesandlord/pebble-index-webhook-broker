package console

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/audio"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/event"
)

// Logger prints transcripts and audio metrics to the process log.
type Logger struct {
	log *slog.Logger
}

func NewLogger(log *slog.Logger) *Logger {
	if log == nil {
		log = slog.Default()
	}
	return &Logger{log: log}
}

func (l *Logger) Name() string { return "console" }

func (l *Logger) Description() string {
	return "Logs transcripts and audio metrics to stdout"
}

func (l *Logger) Handle(_ context.Context, rec event.Recording) error {
	payload := map[string]any{
		"event_id":    rec.ID,
		"received_at": rec.ReceivedAt.UTC().Format("2006-01-02T15:04:05Z"),
		"recorded_at": rec.RecordedAt.UTC().Format("2006-01-02T15:04:05Z"),
		"client":      rec.Client,
		"trigger":     rec.Trigger,
		"transcript":  rec.Transcript,
		"headers":     rec.Headers,
	}
	if rec.AudioMeta.Present {
		payload["audio"] = map[string]any{
			"content_type":        rec.AudioMeta.ContentType,
			"size_bytes":          rec.AudioMeta.SizeBytes,
			"header_size_bytes":   rec.AudioMeta.HeaderSizeBytes,
			"sha256":              rec.AudioMeta.SHA256,
			"container_brand":     rec.AudioMeta.ContainerBrand,
			"duration_ms":         rec.AudioMeta.DurationMs,
			"duration_human":      audio.FormatDuration(rec.AudioMeta.DurationMs),
			"header_size_matches": rec.AudioMeta.HeaderSizeBytes == 0 || rec.AudioMeta.HeaderSizeBytes == int64(rec.AudioMeta.SizeBytes),
		}
	} else {
		payload["audio"] = map[string]any{"present": false}
	}

	raw, _ := json.Marshal(payload)
	l.log.Info("pebble recording", "payload", string(raw))

	if rec.Transcript != "" {
		l.log.Info("transcript", "event_id", rec.ID, "text", rec.Transcript)
	}
	if rec.AudioMeta.Present {
		l.log.Info("audio metrics",
			"event_id", rec.ID,
			"bytes", rec.AudioMeta.SizeBytes,
			"duration", audio.FormatDuration(rec.AudioMeta.DurationMs),
			"sha256", rec.AudioMeta.SHA256,
			"brand", rec.AudioMeta.ContainerBrand,
		)
	}
	return nil
}
