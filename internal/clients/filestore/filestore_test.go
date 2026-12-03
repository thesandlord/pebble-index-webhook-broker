package filestore

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/event"
)

func TestWriterHandle(t *testing.T) {
	root := t.TempDir()
	w, err := New(root)
	if err != nil {
		t.Fatal(err)
	}

	recordedAt := time.Date(2025, 1, 15, 12, 30, 0, 0, time.UTC)
	rec := event.Recording{
		ID:         "abc123",
		ReceivedAt: recordedAt.Add(time.Second),
		RecordedAt: recordedAt,
		Client:     "ring",
		Trigger:    "double-click-hold",
		Transcript: "turn on the lights",
		Audio:      []byte{0, 1, 2, 3},
		AudioMeta: event.AudioMeta{
			Present:     true,
			ContentType: "audio/mp4",
			SizeBytes:   4,
			SHA256:      "deadbeef",
		},
		Headers: map[string]string{"X-Audio-Size": "4"},
	}

	if err := w.Handle(context.Background(), rec); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(root, "2025", "01", "15", "abc123")
	for _, name := range []string{"transcript.txt", "audio.m4a", "meta.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
}

func TestWriterListNewestFirst(t *testing.T) {
	root := t.TempDir()
	w, err := New(root)
	if err != nil {
		t.Fatal(err)
	}

	older := event.Recording{
		ID:         "aaaa1111aaaa1111aaaa1111aaaa1111",
		ReceivedAt: time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC),
		RecordedAt: time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC),
		Client:     "ring",
		Transcript: "older",
	}
	newer := event.Recording{
		ID:         "bbbb2222bbbb2222bbbb2222bbbb2222",
		ReceivedAt: time.Date(2025, 1, 15, 13, 0, 0, 0, time.UTC),
		RecordedAt: time.Date(2025, 1, 15, 13, 0, 0, 0, time.UTC),
		Client:     "ring",
		Transcript: "newer",
		Audio:      []byte{1, 2, 3},
		AudioMeta:  event.AudioMeta{Present: true, SizeBytes: 3},
	}
	if err := w.Handle(context.Background(), older); err != nil {
		t.Fatal(err)
	}
	if err := w.Handle(context.Background(), newer); err != nil {
		t.Fatal(err)
	}

	events, err := w.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("got %d events, want 2", len(events))
	}
	if events[0].ID != newer.ID || events[0].Transcript != "newer" {
		t.Fatalf("first event = %+v, want newest", events[0])
	}
	if events[1].ID != older.ID {
		t.Fatalf("second event = %+v, want oldest", events[1])
	}

	got, err := w.Get(newer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Files.Audio {
		t.Fatal("expected audio file")
	}
	if _, err := w.AudioPath(newer.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AudioPath(older.ID); !os.IsNotExist(err) {
		t.Fatalf("older audio path err = %v, want not exist", err)
	}
}
