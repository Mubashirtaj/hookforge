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
