# syntax=docker/dockerfile:1

# ---- web UI --------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
# Vite writes into ../server/internal/webui/dist (see web/vite.config.ts).
RUN mkdir -p ../server/internal/webui/dist && npm run build

# ---- server --------------------------------------------------------------
# Build on the host's native platform and cross-compile for the target:
# fast multi-arch builds without emulation (the server needs no CGO).
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown

WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/internal/webui/dist ./internal/webui/dist

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
      -trimpath \
      -ldflags "-s -w \
        -X github.com/Lokkisanek/hamstr/server/internal/version.Version=${VERSION} \
        -X github.com/Lokkisanek/hamstr/server/internal/version.Commit=${COMMIT}" \
      -o /out/hamstr ./cmd/hamstr \
 && mkdir -p /out/data /out/backups

# ---- runtime -------------------------------------------------------------
# Distroless: no shell, no package manager, runs as an unprivileged user.
FROM gcr.io/distroless/static-debian12:nonroot

LABEL org.opencontainers.image.title="Hamstr" \
      org.opencontainers.image.description="Self-hosted backup for your whole home" \
      org.opencontainers.image.source="https://github.com/Lokkisanek/hamstr" \
      org.opencontainers.image.licenses="AGPL-3.0-only"

COPY --from=build /out/hamstr /usr/local/bin/hamstr
COPY --from=build --chown=nonroot:nonroot /out/data /data
COPY --from=build --chown=nonroot:nonroot /out/backups /backups

ENV HAMSTR_DATA_DIR=/data \
    HAMSTR_LISTEN_ADDR=:4267
VOLUME ["/data", "/backups"]
EXPOSE 4267

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/usr/local/bin/hamstr", "healthcheck"]

ENTRYPOINT ["/usr/local/bin/hamstr"]
CMD ["serve"]
