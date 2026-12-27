# syntax=docker/dockerfile:1
#
# your_spoti++ image (app only; PostgreSQL is external).
# Build: docker buildx build --platform linux/amd64 -f deploy/docker/Dockerfile -t your_spoti-plusplus .

ARG GO_VERSION=1.27.5
ARG NODE_VERSION=26.15.1

# --- Frontend build ------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-trixie-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
# no install scripts: none of the packages needs one on Linux
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build && node scripts/licenses.mjs

# --- Go build (pure Go, cross-compiled on the build platform) -------------------
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-trixie AS build
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
# Licence notices of the Go code of this platform and of the web bundle. The
# tool runs on the build platform; GOOS and GOARCH only tell it what to list.
RUN go build -o /tmp/licenses ./deploy/licenses \
    && mkdir -p /out \
    && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH /tmp/licenses ./cmd/app > /out/THIRD_PARTY_LICENSES \
    && cat web/dist/.vite/license.md >> /out/THIRD_PARTY_LICENSES \
    && rm -rf web/dist/.vite
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags="-s -w -X github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi.Version=${VERSION}" -o /out/app ./cmd/app
# The runtime image has no shell, so directories are prepared here.
RUN mkdir -p /out/imports

# --- Runtime ---------------------------------------------------------------------
# Distroless: CA certificates and time zones, no shell and no package manager.
# Nothing runs in this stage, files are only copied into it.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.source="https://github.com/Federico-Baldan/your_spoti-plusplus" \
      org.opencontainers.image.licenses="GPL-3.0-only"
COPY --from=build /out/app /usr/local/bin/app
# GPL-3.0: the image carries the license and the copyright notice, and the
# notices of the libraries compiled into it.
COPY LICENSE NOTICE /usr/share/doc/your_spoti-plusplus/
COPY --from=build /out/THIRD_PARTY_LICENSES /usr/share/doc/your_spoti-plusplus/
# /tmp/imports: uploaded Spotify data exports until the import is done.
# The app runs as 99:100 (nobody:users). It is the first process of the
# container: it stops on SIGTERM itself and starts no other programs.
COPY --from=build --chown=99:100 /out/imports /tmp/imports
ENV HTTP_ADDR=:8080 IMPORT_DIR=/tmp/imports
EXPOSE 8080
USER 99:100
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 CMD ["/usr/local/bin/app", "healthcheck"]
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/app"]
CMD ["serve"]
