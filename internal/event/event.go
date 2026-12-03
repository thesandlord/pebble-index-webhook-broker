package event

import "time"

// Recording is a normalized Pebble Index webhook payload.
type Recording struct {
	ID          string            `json:"id"`
	ReceivedAt  time.Time         `json:"received_at"`
	RecordedAt  time.Time         `json:"recorded_at"`
	Client      string            `json:"client"`
	Trigger     string            `json:"trigger,omitempty"`
	Transcript  string            `json:"transcript,omitempty"`
	Audio       []byte            `json:"-"`
	AudioMeta   AudioMeta         `json:"audio,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
}

// AudioMeta describes the raw audio clip attached to a recording.
type AudioMeta struct {
	Present         bool   `json:"present"`
	ContentType     string `json:"content_type,omitempty"`
	SizeBytes       int    `json:"size_bytes"`
	HeaderSizeBytes int64  `json:"header_size_bytes,omitempty"`
	SHA256          string `json:"sha256,omitempty"`
	ContainerBrand  string `json:"container_brand,omitempty"`
	DurationMs      int64  `json:"duration_ms,omitempty"`
}
