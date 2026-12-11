# syntax=docker/dockerfile:1

# ---- build ---------------------------------------------------------------
# Build on the host's native platform and cross-compile for the target:
# fast multi-arch builds without emulation (the server needs no CGO).
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
      -trimpath \
      -ldflags "-s -w \
        -X github.com/Lokkisanek/hamstr/server/internal/version.Version=${VERSION} \
        -X github.com/Lokkisanek/hamstr/server/internal/version.Commit=${COMMIT}" \
      -o /out/hamstr ./cmd/hamstr \
 && mkdir -p /out/data

# ---- runtime -------------------------------------------------------------
# Distroless: no shell, no package manager, runs as an unprivileged user.
FROM gcr.io/distroless/static-debian12:nonroot

LABEL org.opencontainers.image.title="Hamstr" \
      org.opencontainers.image.description="Self-hosted backup for your whole home" \
      org.opencontainers.image.source="https://github.com/Lokkisanek/hamstr" \
      org.opencontainers.image.licenses="AGPL-3.0-only"

COPY --from=build /out/hamstr /usr/local/bin/hamstr
COPY --from=build --chown=nonroot:nonroot /out/data /data

ENV HAMSTR_DATA_DIR=/data \
    HAMSTR_LISTEN_ADDR=:4267
VOLUME ["/data"]
EXPOSE 4267

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/usr/local/bin/hamstr", "healthcheck"]

ENTRYPOINT ["/usr/local/bin/hamstr"]
CMD ["serve"]
