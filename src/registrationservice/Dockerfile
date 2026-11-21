# Stage 1: Build (12-Factor II & V)
FROM golang:1.24-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/registrationservice ./cmd/server

# Stage 2: Minimal immutable runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget \
    && adduser -D -u 10001 appuser

COPY --from=builder /out/registrationservice /usr/local/bin/registrationservice

USER appuser
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/registrationservice"]
CMD ["serve"]
