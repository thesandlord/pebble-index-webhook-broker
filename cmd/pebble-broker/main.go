package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/thesandlord/pebble-index-webhook-broker/internal/broker"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/clients/console"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/clients/filestore"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/clients/muse"
	"github.com/thesandlord/pebble-index-webhook-broker/internal/server"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	addr := env("LISTEN_ADDR", ":8090")
	token := os.Getenv("WEBHOOK_TOKEN")
	outputDir := env("OUTPUT_DIR", "/data")

	handlers := []broker.Handler{console.NewLogger(log)}
	var store *filestore.Writer
	if fs, err := filestore.New(outputDir); err != nil {
		log.Error("filestore disabled", "dir", outputDir, "err", err)
	} else {
		store = fs
		handlers = append(handlers, fs)
		log.Info("filestore enabled", "dir", outputDir)
	}

	// Muse client: emails transcripts to Muse Mail, but only for recordings
	// whose transcript contains one of its trigger phrases (broker routes
	// on phrase match). Disabled when MUSE_EMAIL is empty.
	if museEmail := os.Getenv("MUSE_EMAIL"); museEmail != "" {
		mc := muse.New(log, muse.Config{
			To:       museEmail,
			From:     os.Getenv("MUSE_FROM"),
			SMTPHost: env("SMTP_HOST", "smtp.gmail.com"),
			SMTPPort: envInt("SMTP_PORT", 587),
			SMTPUser: os.Getenv("SMTP_USER"),
			SMTPPass: os.Getenv("SMTP_PASS"),
			Triggers: splitCSV(os.Getenv("MUSE_TRIGGERS")),
		})
		if mc.Configured() {
			handlers = append(handlers, mc)
			log.Info("muse client enabled", "to", museEmail, "triggers", mc.TriggerPhrases())
		} else {
			log.Warn("muse client disabled: set SMTP_USER and SMTP_PASS", "to", museEmail)
		}
	}

	b := broker.New(log, handlers...)
	srv := server.New(b, store, token, log)

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	go func() {
		log.Info("pebble broker listening", "addr", addr, "auth_enabled", token != "")
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	log.Info("shutdown complete")
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
