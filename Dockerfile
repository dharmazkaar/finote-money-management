# Stage 1: Build Go + Templ static binary
FROM golang:1.23-alpine AS builder

WORKDIR /src

COPY go.mod go.su[m] ./
RUN go install github.com/a-h/templ/cmd/templ@v0.2.778

COPY . .

RUN templ generate && \
    go mod tidy && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/finote ./cmd/server

# Stage 2: Minimal runtime image
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata sqlite wget && \
    addgroup -S appuser && \
    adduser -S -G appuser appuser

WORKDIR /app

COPY --from=builder /out/finote /app/finote
COPY --from=builder /src/migrations /app/migrations
COPY --from=builder /src/static /app/static

RUN mkdir -p /app/data && chown -R appuser:appuser /app

USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1

ENTRYPOINT ["/app/finote"]
