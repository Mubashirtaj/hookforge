# HookForge

[Docker image](https://hub.docker.com/r/mubilabs/hookforge) · [Mubashir Taj](https://mubashirtaj.dev/)

HookForge by MubiLabs is a webhook event router written in Go. Your app sends an event to HookForge once; HookForge stores it and delivers it to every active endpoint subscribed to that event.

## What webhooks are for

A webhook is an HTTP request sent when something happens in your app. For example, when a payment succeeds, your app can send `payment.succeeded` to HookForge. HookForge can then deliver that event to separate services such as billing, email, analytics, or fulfillment.

This keeps the source app from needing to know about every downstream service. HookForge records events, routes them by event type, signs deliveries, retries failures, and shows delivery status in the dashboard.

## How an event flows

1. Create a project in the dashboard and copy its API key. The key is shown once; only its SHA-256 hash is stored.
2. Add one or more endpoint URLs to the project. Set event types such as `payment.succeeded`, or `*` to receive all event types.
3. Your app sends an event to `POST /v1/events` with the project API key.
4. HookForge stores the event and creates one pending delivery job for every active matching endpoint.
5. Five workers process jobs from a bounded queue. Successful `2xx` responses mark jobs as `success`; failures are retried and eventually marked `dead`.

## Features

- Multiple isolated projects with one-time API-key display and SHA-256 hash storage.
- Event storage with the original JSON payload.
- Active endpoint routing by exact event type or wildcard (`*`).
- Per-project rate limit: 60 events per minute, with a burst of 20. Event request bodies are limited to 1 MiB.
- Bounded delivery queue (100 jobs) and a fixed pool of five workers.
- Immediate poller wake-up after new events, plus a one-second polling interval.
- HMAC-SHA256 delivery signatures.
- Exponential retries: 20, 40, 80, and 160 seconds; the fifth failed attempt becomes a dead-letter job.
- Dashboard controls for endpoint editing/deletion and manually sending a job again.
- Cursor-based “Load more” pagination for recent events.
- Outbound webhook requests are restricted to public IP addresses; redirects are not followed.

## Run with Docker Compose

Docker Compose stores the SQLite database in the named `webhook_data` volume mounted at `/app/data`. Container restarts and `docker compose down` do not delete that volume.

```bash
docker compose up -d --build
docker compose logs -f webhook-engine
```

Open [http://localhost:8080/login](http://localhost:8080/login). If `WEBHOOK_ADMIN_PASSWORD` is not set, HookForge generates a random temporary password and prints it in the startup logs. That password changes when the container restarts. For a stable login, generate a secret and set it in your local, git-ignored `.env` file:

```bash
openssl rand -hex 32
```

Copy the output into `.env`:

```dotenv
WEBHOOK_ADMIN_PASSWORD=put-the-generated-value-here
```

Then recreate the service:

```bash
docker compose up -d --build
```

The configured password must be at least 16 bytes. Keep `.env` private and do not commit it. The Compose port is bound to `127.0.0.1`; use a TLS reverse proxy for remote access rather than exposing the plain-HTTP port directly.

Useful container commands:

```bash
docker compose ps
docker compose logs -f webhook-engine
docker compose stop
docker compose down
```

`docker compose down -v` permanently removes the named database volume and its data. Do not use `-v` if you want to keep your projects and events.

## Build or push the image

The root `Dockerfile` uses a multi-stage build: Go compiles a static binary, then the final `gcr.io/distroless/static-debian12:nonroot` image contains the binary, web assets, and CA certificates without a shell or package manager. The app runs as non-root UID `100:101`, matching the earlier Alpine image so existing named database volumes remain writable, and declares `/app/data` as a volume.

```bash
docker build -t mubilabs/hookforge:latest .
docker image ls mubilabs/hookforge
```

After authenticating to your image registry, push it with:

```bash
docker push mubilabs/hookforge:latest
```

The Compose file builds locally using the same image tag. The source `Dockerfile` is:

```dockerfile
FROM golang:1.27-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/hookforge ./cmd/server
RUN mkdir -p /out/data && chmod 0770 /out/data

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder --chown=100:101 /out/hookforge /app/hookforge
COPY --from=builder --chown=100:101 /out/data/ /app/data/
COPY --chown=100:101 web/ /app/web/

USER 100:101
VOLUME ["/app/data"]
EXPOSE 8080
ENTRYPOINT ["/app/hookforge"]
```

## Send an event

Send a JSON envelope containing `event_type` and `payload`. Use the API key returned when you created the project:

```bash
curl -i -X POST http://localhost:8080/v1/events \
  -H 'Authorization: Bearer wh_live_YOUR_PROJECT_KEY' \
  -H 'Content-Type: application/json' \
  -d '{"event_type":"payment.succeeded","payload":{"payment_id":"pay_123","amount":42}}'
```

An accepted request returns `202 Accepted`, an event ID, and the number of delivery jobs created:

```json
{
  "event_id": "evt_...",
  "status": "accepted",
  "delivery_jobs_created": 2
}
```

The webhook receiver gets the `payload` JSON as its request body. HookForge also sends:

- `X-Webhook-Event`: event type, for example `payment.succeeded`
- `X-Webhook-Event-ID`: HookForge event ID
- `X-Webhook-Signature`: `sha256=<hex HMAC-SHA256 of the raw request body>`

Verify the signature at your receiver using the endpoint signing secret shown once when the endpoint is created. Compute HMAC-SHA256 over the exact raw request body and compare the resulting `sha256=<hex>` value with `X-Webhook-Signature` using a constant-time comparison.

## Dashboard

- `/login`: sign in with `WEBHOOK_ADMIN_PASSWORD` or the temporary password printed at startup.
- `/`: list projects or create a project. Copy the project API key when it is first shown.
- Open a project to add, edit, or delete endpoints and inspect recent events and delivery jobs.
- **Send now** queues a job for immediate delivery and resets its retry counter.
- Deleting an endpoint also deletes its delivery-job history. A currently processing delivery prevents endpoint deletion.

## Run locally

With Go 1.27.4 or newer:

```bash
go test ./...
go run ./cmd/server
```

The local database is stored at `./data/webhooks.db`. The same admin password rules apply; if the environment variable is unset, a temporary password is printed in the console.

## Operational notes

- The delivery worker accepts only `http` and `https` endpoint URLs that resolve to public IP addresses. Localhost and private-network targets are blocked.
- Redirect responses are treated as delivery failures; HookForge does not follow them.
- Jobs are delivered at least once. If a process stops while a request is in flight, a delivery may be retried after restart.
- The Compose port mapping is local-only and plain HTTP. Put the service behind HTTPS before allowing remote users to log in.
