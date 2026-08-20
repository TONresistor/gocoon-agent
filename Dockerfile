# syntax=docker/dockerfile:1.7

FROM alpine:3.21 AS cocoon-assets
RUN apk add --no-cache bash curl coreutils tar
WORKDIR /src
COPY scripts/fetch-gocoon-assets.sh scripts/fetch-gocoon-assets.sh
ARG TARGETOS
ARG TARGETARCH
RUN ASSETS_DIR=/out GOCOON_TARGETS="${TARGETOS}-${TARGETARCH}" ./scripts/fetch-gocoon-assets.sh

FROM golang:1.25.5-alpine3.21 AS builder
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=cocoon-assets /out/ internal/runner/assets/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build \
      -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/gocoon-agent ./cmd/gocoon-agent

FROM alpine:3.21
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
LABEL org.opencontainers.image.title="gocoon-agent" \
      org.opencontainers.image.description="Standalone Telegram AI agent using local COCOON inference and a TON wallet" \
      org.opencontainers.image.source="https://github.com/TONresistor/gocoon-agent" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.licenses="Apache-2.0"
RUN apk add --no-cache ca-certificates tini && \
    addgroup -g 1000 -S agent && \
    adduser -u 1000 -S -G agent -h /data -s /sbin/nologin agent && \
    mkdir -p /data/.gocoon-agent && \
    chown agent:agent /data/.gocoon-agent && \
    chmod 0700 /data/.gocoon-agent
COPY --from=builder --chown=root:root --chmod=0755 /out/gocoon-agent /usr/local/bin/gocoon-agent
COPY --chown=root:root --chmod=0644 LICENSE NOTICE THIRD_PARTY_NOTICES.md /usr/share/licenses/gocoon-agent/
VOLUME ["/data/.gocoon-agent"]
WORKDIR /data
USER agent:agent
ENV HOME=/data
ENTRYPOINT ["/sbin/tini", "--", "/usr/local/bin/gocoon-agent"]
CMD ["start"]
