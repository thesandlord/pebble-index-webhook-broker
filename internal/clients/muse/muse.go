// Package muse forwards Pebble voice transcripts to Muse by email
// (Muse Mail). It only receives events whose transcript contains one of
// its trigger phrases — the broker fans out to it on phrase match, so
// ordinary recordings never reach Muse.
package muse

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
	"time"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/event"
)

// Config wires the Muse email client.
type Config struct {
	To       string   // Muse Mail address, e.g. muse@muse.ai
	From     string   // sender address; defaults to SMTPUser when empty
	SMTPHost string   // e.g. smtp.gmail.com
	SMTPPort int      // e.g. 587 (STARTTLS)
	SMTPUser string   // SMTP username (Gmail address)
	SMTPPass string   // SMTP password — a Gmail app password, not the Google password
	Triggers []string // trigger phrases; defaults to ["muse", "hey muse"]
}

// Client emails triggered transcripts to Muse.
type Client struct {
	log      *slog.Logger
	to       string
	from     string
	smtpHost string
	smtpPort int
	smtpUser string
	smtpPass string
	triggers []string
}

func New(log *slog.Logger, cfg Config) *Client {
	if log == nil {
		log = slog.Default()
	}
	from := cfg.From
	if from == "" {
		from = cfg.SMTPUser
	}
	triggers := cfg.Triggers
	if len(triggers) == 0 {
		triggers = []string{"muse", "hey muse"}
	}
	return &Client{
		log:      log,
		to:       cfg.To,
		from:     from,
		smtpHost: cfg.SMTPHost,
		smtpPort: cfg.SMTPPort,
		smtpUser: cfg.SMTPUser,
		smtpPass: cfg.SMTPPass,
		triggers: triggers,
	}
}

func (c *Client) Name() string { return "muse" }

func (c *Client) Description() string {
	return fmt.Sprintf("Emails transcripts containing %s to Muse", strings.Join(c.triggers, " / "))
}

// TriggerPhrases advertises this client's trigger phrases to the broker.
func (c *Client) TriggerPhrases() []string { return c.triggers }

// Configured reports whether the client has everything it needs to send.
func (c *Client) Configured() bool {
	return c.to != "" && c.smtpHost != "" && c.smtpUser != "" && c.smtpPass != ""
}

func (c *Client) Handle(_ context.Context, rec event.Recording) error {
	if strings.TrimSpace(rec.Transcript) == "" {
		c.log.Info("muse: skipping event with no transcript", "event_id", rec.ID)
		return nil
	}
	if err := c.send(rec); err != nil {
		return fmt.Errorf("muse: send email: %w", err)
	}
	c.log.Info("muse: transcript emailed", "event_id", rec.ID, "to", c.to)
	return nil
}

func (c *Client) send(rec event.Recording) error {
	subject := "Pebble: " + truncate(strings.NewReplacer("\r", " ", "\n", " ").Replace(rec.Transcript), 60)

	var b strings.Builder
	fmt.Fprintf(&b, "Voice note from Pebble Index (event %s)\r\n", rec.ID)
	fmt.Fprintf(&b, "Recorded: %s\r\n", rec.RecordedAt.Format(time.RFC3339))
	if rec.Trigger != "" {
		fmt.Fprintf(&b, "Trigger: %s\r\n", rec.Trigger)
	}
	if rec.AudioMeta.Present {
		fmt.Fprintf(&b, "Audio: %d bytes\r\n", rec.AudioMeta.SizeBytes)
	}
	b.WriteString("\r\n")
	b.WriteString(rec.Transcript)
	b.WriteString("\r\n")

	msg := "From: " + c.from + "\r\n" +
		"To: " + c.to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + b.String()

	addr := fmt.Sprintf("%s:%d", c.smtpHost, c.smtpPort)
	auth := smtp.PlainAuth("", c.smtpUser, c.smtpPass, c.smtpHost)
	return smtp.SendMail(addr, auth, c.from, []string{c.to}, []byte(msg))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
