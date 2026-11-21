# Stage 1: Build (zero external Go dependencies)
FROM golang:1.24-alpine AS builder
WORKDIR /app

COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/loadgenerator ./cmd/loadgen

# Stage 2: Minimal runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates \
    && adduser -D -u 10001 appuser

COPY --from=builder /out/loadgenerator /usr/local/bin/loadgenerator

USER appuser
ENTRYPOINT ["/usr/local/bin/loadgenerator"]
