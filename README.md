# Pebble Index webhook broker

Small Go service that accepts Pebble Index `multipart/form-data` webhooks and fans them out to in-process handlers (clients). Designed for Tailscale exposure — no public ingress required.

## Run with Docker

Every push to `main` publishes the image (also on `v*.*.*` tags). `latest` tracks `main`; each build is also tagged `sha-<short>`. `linux/amd64` and `linux/arm64`.

GitHub creates that package as private, and it has no API to change visibility, which is why the publish job cannot do it. Set it to **Public** once under package settings. After that, later pushes stay public and `docker pull` needs no login:

https://github.com/users/thesandlord/packages/container/package/pebble-index-webhook-broker/settings

Making it public is permanent.

```
ghcr.io/thesandlord/pebble-index-webhook-broker:latest
```

Copy the env template, set at least `WEBHOOK_TOKEN`, and mount a directory for recordings:

```bash
cp .env.example .env
mkdir -p data

docker run -d \
  --name pebble-broker \
  --restart unless-stopped \
  -p 8090:8090 \
  --env-file .env \
  -v "$PWD/data:/data" \
  ghcr.io/thesandlord/pebble-index-webhook-broker:latest
```

`--env-file` is what loads `.env` into the container. Values are taken literally: the shell does not expand them, and quotation marks become part of the value, so leave quotes off. Keep `OUTPUT_DIR=/data` so it matches the volume, and `LISTEN_ADDR=:8090` so it matches the published port.

Compose does the same thing with `env_file`:

```yaml
services:
  pebble-broker:
    image: ghcr.io/thesandlord/pebble-index-webhook-broker:latest
    container_name: pebble-broker
    restart: unless-stopped
    ports:
      - "8090:8090"
    env_file: .env
    volumes:
      - ./data:/data
```

```bash
docker compose up -d
docker compose logs -f pebble-broker
```

To pick up a new `latest`:

```bash
docker compose pull
docker compose up -d
```

## Pebble app setup

1. Start the broker with the command above.
2. Copy your Mac's Tailscale URL, e.g. `http://100.x.x.x:8090/webhook/pebble` or `http://<host>.<tailnet>.ts.net:8090/webhook/pebble`.
3. In the Pebble app → Index → Webhook:
   - **URL:** `http://<tailscale-host>:8090/webhook/pebble`
   - **Send:** transcription + audio (or both)
   - **Header:** `Authorization: Bearer <WEBHOOK_TOKEN>`
4. Record a test clip and watch broker logs, or open `http://<tailscale-host>:8090/` for the dashboard.

The dashboard is on the **same port** as the webhook (`:8090`). `GET /` lists listening clients and every recording on disk; `POST /webhook/pebble` stays bearer-authenticated. The UI itself is unauthenticated and relies on Tailscale.

> Pebble sends HTTPS in production docs, but HTTP over Tailscale is fine on your private tailnet. If the app requires HTTPS, put Caddy/nginx in front or use Tailscale Serve.

## Architecture

```
Pebble Index --POST multipart--> /webhook/pebble
                                      |
                                      v
                                 Parse + normalize
                                      |
                                      v
                                   Broker
                          +-----------+-----------+
                          v                       v
                    console client          filestore client
                                                      |
                                                      v
                                               GET /  dashboard
                                               (same port :8090)
```

Handlers implement:

```go
type Handler interface {
    Name() string
    Handle(ctx context.Context, rec event.Recording) error
}
```

Register new clients in `cmd/pebble-broker/main.go`:

```go
b := broker.New(log,
    console.NewLogger(log),
    myclient.New(...),
)
```

## Phrase routing

Handlers can opt into trigger phrases by implementing:

```go
TriggerPhrases() []string
```

The broker only delivers an event to such a handler when the transcript
contains one of its phrases (case-insensitive, word-boundary match, so
"muse" matches "hey Muse!" but not "amusement"). Handlers without
`TriggerPhrases` keep receiving every event. This is how the Muse client
below stays quiet until you actually address it — say "Hey Muse, ..."
into the ring and only that recording gets forwarded.

## Webhook payload (normalized)

| Field | Source |
|-------|--------|
| `transcript` | multipart `transcription` |
| `recorded_at` | multipart `recordedAt` (ms epoch) |
| `client` | multipart `client` (`ring`) |
| `trigger` | header `X-Index-Trigger` |
| `audio` | multipart `audio` (`audio/mp4`) |
| `audio_meta` | derived (size, sha256, duration, container brand) |

## Local dev

`go run` does not load `.env`. Export it yourself:

```bash
cp .env.example .env
set -a
. ./.env
set +a
go run ./cmd/pebble-broker
```

Test with curl:

```bash
curl -sS -X POST http://127.0.0.1:8090/webhook/pebble \
  -H "Authorization: Bearer change-me-to-a-long-random-string" \
  -F 'transcription=hello from pebble' \
  -F 'recordedAt=1735689600000' \
  -F 'client=ring' \
  -F 'audio=@/path/to/clip.m4a;type=audio/mp4'
```

## Env

| Variable | Default | Description |
|----------|---------|-------------|
| `WEBHOOK_TOKEN` | _(empty)_ | Bearer token; empty disables auth (dev only) |
| `LISTEN_ADDR` | `:8090` | HTTP listen address |
| `OUTPUT_DIR` | `/data` | Host-mounted directory for saved recordings |

## File output

Each webhook is written under `OUTPUT_DIR/YYYY/MM/DD/<event_id>/`:

```
data/
  2025/01/15/<event_id>/
    transcript.txt   # plain text
    audio.m4a        # raw clip (when sent)
    meta.json        # timestamps, trigger, audio metrics, headers
```

Mount that directory at `/data` in the container.

## Muse client (phrase-triggered)

The `muse` client emails a recording's transcript to Muse (Muse Mail)
when the transcript contains one of its trigger phrases (default:
`muse`, `hey muse`). Say "Hey Muse, remind me to ..." into the ring and
the transcript lands in chat; anything without the phrase is never
forwarded. The audio clip itself stays on disk (see File output above) —
only the transcript is emailed.

| Variable | Default | Description |
|----------|---------|-------------|
| `MUSE_EMAIL` | _(empty)_ | Muse Mail address to send to; empty disables the client |
| `MUSE_FROM` | `SMTP_USER` | Sender address |
| `MUSE_TRIGGERS` | `muse,hey muse` | Comma-separated trigger phrases |
| `SMTP_HOST` | `smtp.gmail.com` | SMTP server |
| `SMTP_PORT` | `587` | SMTP port (STARTTLS) |
| `SMTP_USER` | _(empty)_ | SMTP username (your Gmail address) |
| `SMTP_PASS` | _(empty)_ | SMTP password — a Gmail app password, not your Google password |

Set them in `.env` (see `.env.example`). Leave `MUSE_EMAIL` empty to disable the client.

## Dashboard

Open `http://<host>:8090/` (or the Tailscale URL without `/webhook/pebble`).

| Path | Description |
|------|-------------|
| `GET /` | HTML UI: listening clients + message log |
| `GET /api/clients` | JSON list of in-process handlers |
| `GET /api/events` | JSON list of recordings (from filestore) |
| `GET /api/events/{id}/audio` | Raw `audio.m4a` clip |

The message log is read from `OUTPUT_DIR` — the same files the filestore client writes.
