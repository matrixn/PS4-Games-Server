# SPDX-License-Identifier: GPL-2.0-only
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=0.2.1
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal
RUN RELEASE_DATE="$(date -u +%Y-%m-%d)" && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.releaseDate=$RELEASE_DATE" -o /ps4-server ./cmd/ps4-server

# Prepare architecture-independent files on the builder's CPU. The target stage
# executes no RUN commands, so amd64/arm64 image builds do not require emulation.
FROM --platform=$BUILDPLATFORM alpine:3.23 AS runtime-files
RUN apk add --no-cache ca-certificates curl && addgroup -g 10001 ps4 && adduser -D -u 10001 -G ps4 ps4 && mkdir /config /data /packages /media-streams \
 && curl -fsSL "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp" -o /usr/local/bin/yt-dlp \
 && chmod 0755 /usr/local/bin/yt-dlp

FROM alpine:3.23
RUN apk add --no-cache python3 nodejs ffmpeg
COPY --from=runtime-files /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=runtime-files /etc/passwd /etc/group /etc/
COPY --from=runtime-files --chown=10001:10001 /config /config
COPY --from=runtime-files --chown=10001:10001 /data /data
COPY --from=runtime-files --chown=10001:10001 /media-streams /media-streams
COPY --from=runtime-files /packages /packages
COPY --from=runtime-files /usr/local/bin/yt-dlp /usr/local/bin/yt-dlp
COPY --from=build /ps4-server /usr/local/bin/ps4-server
USER 10001:10001
WORKDIR /data
ENV PS4_DATA_DIR=/data
EXPOSE 8080
VOLUME ["/config", "/data"]
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s CMD ["/usr/local/bin/ps4-server", "health", "-config", "/config/config.json"]
ENTRYPOINT ["/usr/local/bin/ps4-server"]
CMD ["-config", "/config/config.json"]
