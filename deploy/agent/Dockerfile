# Multi-stage build for the remote agent (CGO-free); use the repository root as context.
FROM golang:1.27.5-alpine AS build
WORKDIR /src
ENV GOTOOLCHAIN=auto
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=1.0.0
RUN CGO_ENABLED=0 go build -ldflags="-s -w -X github.com/omidfarhang/status-omid-dev/internal/version.Version=${VERSION}" -o /out/status-agent ./cmd/agent

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata libcap
WORKDIR /app
COPY --from=build /out/status-agent /usr/local/bin/status-agent
# Optional ICMP: grant CAP_NET_RAW on the binary (image may still need --cap-add=NET_RAW at runtime).
RUN setcap cap_net_raw+ep /usr/local/bin/status-agent || true
ENV DATA_DIR=/data
RUN mkdir -p /data && chown 65534:65534 /data
VOLUME ["/data"]
# Optional agent-local status page (off by default; publish only when enabled via main config).
EXPOSE 8090
USER nobody
ENTRYPOINT ["/usr/local/bin/status-agent"]
