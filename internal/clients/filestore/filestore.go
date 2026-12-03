package filestore

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/event"
)

// Writer persists recordings to disk under a host-mounted directory.
type Writer struct {
	root string
}

func New(root string) (*Writer, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("output directory is required")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}
	return &Writer{root: root}, nil
}

func (w *Writer) Name() string { return "filestore" }

func (w *Writer) Description() string {
	return "Persists recordings to " + w.root
}

func (w *Writer) Handle(_ context.Context, rec event.Recording) error {
	dir := filepath.Join(
		w.root,
		rec.RecordedAt.UTC().Format("2006"),
		rec.RecordedAt.UTC().Format("01"),
		rec.RecordedAt.UTC().Format("02"),
		rec.ID,
	)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create event dir: %w", err)
	}

	if rec.Transcript != "" {
		if err := os.WriteFile(filepath.Join(dir, "transcript.txt"), []byte(rec.Transcript), 0o644); err != nil {
			return fmt.Errorf("write transcript: %w", err)
		}
	}

	if rec.AudioMeta.Present && len(rec.Audio) > 0 {
		if err := os.WriteFile(filepath.Join(dir, "audio.m4a"), rec.Audio, 0o644); err != nil {
			return fmt.Errorf("write audio: %w", err)
		}
	}

	meta := Event{
		ID:         rec.ID,
		ReceivedAt: rec.ReceivedAt.UTC(),
		RecordedAt: rec.RecordedAt.UTC(),
		Client:     rec.Client,
		Trigger:    rec.Trigger,
		Transcript: rec.Transcript,
		Audio:      rec.AudioMeta,
		Headers:    rec.Headers,
		Files: SavedFiles{
			Transcript: rec.Transcript != "",
			Audio:      rec.AudioMeta.Present && len(rec.Audio) > 0,
		},
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal meta: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), raw, 0o644); err != nil {
		return fmt.Errorf("write meta: %w", err)
	}

	return nil
}

// Event is a persisted recording as stored on disk (source of truth for the UI).
type Event struct {
	ID         string            `json:"id"`
	ReceivedAt time.Time         `json:"received_at"`
	RecordedAt time.Time         `json:"recorded_at"`
	Client     string            `json:"client"`
	Trigger    string            `json:"trigger,omitempty"`
	Transcript string            `json:"transcript,omitempty"`
	Audio      event.AudioMeta   `json:"audio"`
	Headers    map[string]string `json:"headers,omitempty"`
	Files      SavedFiles        `json:"files"`
	dir        string
}

// SavedFiles notes which artifacts exist next to meta.json.
type SavedFiles struct {
	Transcript bool `json:"transcript"`
	Audio      bool `json:"audio"`
}

// List returns all stored events, newest received first.
func (w *Writer) List() ([]Event, error) {
	var events []Event
	err := filepath.WalkDir(w.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "meta.json" {
			return nil
		}
		ev, err := readEvent(path)
		if err != nil {
			return nil
		}
		events = append(events, ev)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(events, func(i, j int) bool {
		return events[i].ReceivedAt.After(events[j].ReceivedAt)
	})
	return events, nil
}

// Get returns a single event by ID.
func (w *Writer) Get(id string) (Event, error) {
	if !validEventID(id) {
		return Event{}, os.ErrNotExist
	}
	var found Event
	ok := false
	err := filepath.WalkDir(w.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "meta.json" {
			return nil
		}
		if filepath.Base(filepath.Dir(path)) != id {
			return nil
		}
		ev, err := readEvent(path)
		if err != nil {
			return err
		}
		found = ev
		ok = true
		return fs.SkipAll
	})
	if err != nil {
		return Event{}, err
	}
	if !ok {
		return Event{}, os.ErrNotExist
	}
	return found, nil
}

// AudioPath returns the on-disk path of an event's audio clip.
func (w *Writer) AudioPath(id string) (string, error) {
	ev, err := w.Get(id)
	if err != nil {
		return "", err
	}
	if !ev.Files.Audio || ev.dir == "" {
		return "", os.ErrNotExist
	}
	p := filepath.Join(ev.dir, "audio.m4a")
	if _, err := os.Stat(p); err != nil {
		return "", err
	}
	return p, nil
}

func readEvent(path string) (Event, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Event{}, err
	}
	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil {
		return Event{}, err
	}
	if ev.ID == "" {
		return Event{}, fmt.Errorf("missing event id")
	}
	ev.dir = filepath.Dir(path)
	if !ev.Files.Audio {
		if _, err := os.Stat(filepath.Join(ev.dir, "audio.m4a")); err == nil {
			ev.Files.Audio = true
		}
	}
	if !ev.Files.Transcript {
		if _, err := os.Stat(filepath.Join(ev.dir, "transcript.txt")); err == nil {
			ev.Files.Transcript = true
		}
	}
	return ev, nil
}

func validEventID(id string) bool {
	if n := len(id); n < 8 || n > 64 {
		return false
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}
