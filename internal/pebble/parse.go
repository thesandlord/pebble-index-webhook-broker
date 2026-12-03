package pebble

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/audio"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/event"
)

// ParseRecording builds a typed event from a Pebble Index multipart webhook.
func ParseRecording(r *http.Request, receivedAt time.Time) (event.Recording, error) {
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return event.Recording{}, fmt.Errorf("parse content-type: %w", err)
	}
	if !strings.HasPrefix(mediaType, "multipart/") {
		return event.Recording{}, fmt.Errorf("expected multipart/form-data, got %q", mediaType)
	}

	reader := multipart.NewReader(r.Body, params["boundary"])
	rec := event.Recording{
		ID:         newEventID(),
		ReceivedAt: receivedAt,
		Headers:    selectedHeaders(r.Header),
		Trigger:    strings.TrimSpace(r.Header.Get("X-Index-Trigger")),
	}

	var audioBytes []byte
	var audioType string

	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return event.Recording{}, fmt.Errorf("read multipart: %w", err)
		}

		name := part.FormName()
		switch name {
		case "transcription", "transcript":
			b, err := io.ReadAll(io.LimitReader(part, 1<<20))
			if err != nil {
				return event.Recording{}, fmt.Errorf("read transcription: %w", err)
			}
			rec.Transcript = strings.TrimSpace(string(b))
		case "audio":
			audioType = part.Header.Get("Content-Type")
			b, err := io.ReadAll(io.LimitReader(part, 32<<20))
			if err != nil {
				return event.Recording{}, fmt.Errorf("read audio: %w", err)
			}
			audioBytes = b
		case "recordedAt":
			b, err := io.ReadAll(io.LimitReader(part, 64))
			if err != nil {
				return event.Recording{}, fmt.Errorf("read recordedAt: %w", err)
			}
			ms, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
			if err != nil {
				return event.Recording{}, fmt.Errorf("parse recordedAt: %w", err)
			}
			rec.RecordedAt = time.UnixMilli(ms)
		case "client":
			b, err := io.ReadAll(io.LimitReader(part, 64))
			if err != nil {
				return event.Recording{}, fmt.Errorf("read client: %w", err)
			}
			rec.Client = strings.TrimSpace(string(b))
		default:
			_, _ = io.Copy(io.Discard, part)
		}
		_ = part.Close()
	}

	if rec.RecordedAt.IsZero() {
		rec.RecordedAt = receivedAt
	}
	if rec.Client == "" {
		rec.Client = "ring"
	}

	if len(audioBytes) > 0 {
		metrics := audio.Analyze(audioBytes)
		var headerSize int64
		if v := strings.TrimSpace(r.Header.Get("X-Audio-Size")); v != "" {
			headerSize, _ = strconv.ParseInt(v, 10, 64)
		}
		rec.Audio = audioBytes
		rec.AudioMeta = event.AudioMeta{
			Present:         true,
			ContentType:     audioType,
			SizeBytes:       metrics.SizeBytes,
			HeaderSizeBytes: headerSize,
			SHA256:          metrics.SHA256,
			ContainerBrand:  metrics.ContainerBrand,
			DurationMs:      metrics.DurationMs,
		}
		if rec.AudioMeta.ContentType == "" {
			rec.AudioMeta.ContentType = "audio/mp4"
		}
	}

	return rec, nil
}

func selectedHeaders(h http.Header) map[string]string {
	keys := []string{
		"X-Audio-Size",
		"X-Index-Trigger",
		"User-Agent",
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v := strings.TrimSpace(h.Get(k)); v != "" {
			out[k] = v
		}
	}
	return out
}

func newEventID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
