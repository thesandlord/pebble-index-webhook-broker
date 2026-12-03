# syntax=docker/dockerfile:1

FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/pebble-broker ./cmd/pebble-broker

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget
LABEL org.opencontainers.image.source="https://github.com/thesandlord/pebble-index-webhook-broker"
LABEL org.opencontainers.image.description="Pebble Index webhook broker"
LABEL org.opencontainers.image.licenses="MIT"
COPY --from=build /out/pebble-broker /usr/local/bin/pebble-broker
EXPOSE 8090
ENTRYPOINT ["/usr/local/bin/pebble-broker"]
