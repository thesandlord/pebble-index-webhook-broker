package pebble

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseRecording(t *testing.T) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)

	_ = w.WriteField("transcription", "turn off the kitchen lights")
	_ = w.WriteField("recordedAt", "1735689600000")
	_ = w.WriteField("client", "ring")

	part, err := w.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="audio"; filename="clip.m4a"`},
		"Content-Type":        {"audio/mp4"},
	})
	if err != nil {
		t.Fatal(err)
	}
	audio := minimalM4A()
	if _, err := part.Write(audio); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()

	req := httptest.NewRequest(http.MethodPost, "/webhook/pebble", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Audio-Size", "42")
	req.Header.Set("X-Index-Trigger", "double-click-hold")

	rec, err := ParseRecording(req, time.Unix(0, 0))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if rec.Transcript != "turn off the kitchen lights" {
		t.Fatalf("transcript=%q", rec.Transcript)
	}
	if rec.Client != "ring" {
		t.Fatalf("client=%q", rec.Client)
	}
	if rec.Trigger != "double-click-hold" {
		t.Fatalf("trigger=%q", rec.Trigger)
	}
	if !rec.AudioMeta.Present {
		t.Fatal("expected audio")
	}
	if rec.AudioMeta.SizeBytes != len(audio) {
		t.Fatalf("size=%d want %d", rec.AudioMeta.SizeBytes, len(audio))
	}
	if rec.AudioMeta.SHA256 == "" {
		t.Fatal("expected sha256")
	}
}

func TestParseRecordingRejectsNonMultipart(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	_, err := ParseRecording(req, time.Now())
	if err == nil {
		t.Fatal("expected error")
	}
}

// minimalM4A returns a tiny valid-enough MP4 with ftyp + moov/mvhd for metrics.
func minimalM4A() []byte {
	ftyp := []byte{
		0, 0, 0, 20, 'f', 't', 'y', 'p',
		'M', '4', 'A', ' ',
		0, 0, 0, 0,
		'M', '4', 'A', ' ',
	}
	mvhd := []byte{
		0,       // version
		0, 0, 0, // flags
		0, 0, 0, 0, 0, 0, 0, 0, // creation
		0, 0, 0, 0, 0, 0, 0, 0, // modification
		0, 0, 0, 1, // timescale = 1
		0, 0, 0, 5, // duration = 5
		0, 1, 0, 0, // rate 1.0
	}
	mvhdBox := append(append([]byte{0, 0, 0, 0}, 'm', 'v', 'h', 'd'), mvhd...)
	mvhdBox[0] = byte(len(mvhdBox) >> 24)
	mvhdBox[1] = byte(len(mvhdBox) >> 16)
	mvhdBox[2] = byte(len(mvhdBox) >> 8)
	mvhdBox[3] = byte(len(mvhdBox))

	moovBody := append(append([]byte{0, 0, 0, 0}, 'm', 'o', 'o', 'v'), mvhdBox...)
	moovBody[0] = byte(len(moovBody) >> 24)
	moovBody[1] = byte(len(moovBody) >> 16)
	moovBody[2] = byte(len(moovBody) >> 8)
	moovBody[3] = byte(len(moovBody))

	return append(ftyp, moovBody...)
}
