# syntax=docker/dockerfile:1

FROM node:24-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci
COPY web/ ./
COPY internal/webui/website.txt /src/internal/webui/website.txt
RUN npm run build

FROM golang:1.27-alpine AS go-builder
WORKDIR /src
ARG VERSION=dev
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-builder /src/internal/webui/dist ./internal/webui/dist
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/ipgw-web ./cmd/ipgw-web

FROM alpine:3.25
LABEL org.opencontainers.image.title="IPGW-Meta WebUI" \
      org.opencontainers.image.description="NEU Campus Network Authentication Headless WebUI & Multi-NIC Auto-Reconnect" \
      org.opencontainers.image.source="https://github.com/UnbalancedCat/ipgw-meta" \
      org.opencontainers.image.documentation="https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/reference/webui.md" \
      org.opencontainers.image.licenses="MIT"
RUN apk add --no-cache ca-certificates tzdata su-exec \
    && mkdir -p /data && chmod 700 /data
COPY --from=go-builder /out/ipgw-web /usr/local/bin/ipgw-web
COPY scripts/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN sed -i 's/\r$//' /usr/local/bin/docker-entrypoint.sh \
    && chmod 755 /usr/local/bin/docker-entrypoint.sh

WORKDIR /data
# PUID usually has no passwd entry here, so su-exec sets HOME to "/". Keep the
# per-user config base, which holds the reconnect locks, on the writable volume.
ENV IPGW_RUNTIME=docker \
    IPGW_CONFIG=/data/config.yaml \
    XDG_CONFIG_HOME=/data/.config \
    IPGW_WEB_LISTEN=0.0.0.0:19234 \
    PUID=1000 \
    PGID=1000

EXPOSE 19234
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${IPGW_WEB_PORT:-19234}/api/v1/health" >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
