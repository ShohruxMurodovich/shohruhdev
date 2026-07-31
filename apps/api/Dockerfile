# syntax=docker/dockerfile:1.7

# ---------------------------------------------------------------------------
# build
# ---------------------------------------------------------------------------
FROM golang:1.25-alpine AS build

# git is needed for VCS stamping; ca-certificates for module downloads over TLS.
RUN apk add --no-cache git ca-certificates

WORKDIR /src

# Copy manifests first so the module cache layer survives source-only changes.
# Without this split, every edit to a .go file re-downloads the whole dependency
# graph — which for this project is a few hundred modules.
COPY apps/api/go.mod apps/api/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY apps/api/ ./

ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH

# CGO_ENABLED=0 produces a static binary, which is what makes the distroless
# runtime stage possible — a cgo binary would need libc present at runtime.
#
# -trimpath strips local filesystem paths from the binary, so a panic trace does
# not leak /Users/macboo/... into production logs.
#
# -s -w drop the symbol table and DWARF data, roughly halving binary size. The
# tradeoff is no gdb symbols in production, which is acceptable given traces and
# structured logs are the actual debugging surface.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath \
      -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/api ./cmd/api

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# ---------------------------------------------------------------------------
# runtime — api
# ---------------------------------------------------------------------------
# Distroless: no shell, no package manager, no busybox. If an attacker achieves
# code execution there is nothing to pivot with — no sh to spawn, no curl to
# exfiltrate with, no apk to install tools.
#
# This is why cmd/api has a -healthcheck flag: the usual `HEALTHCHECK CMD curl`
# is impossible here, so the binary probes itself.
FROM gcr.io/distroless/static-debian12:nonroot AS api

COPY --from=build /out/api /api

# Non-root by image default (uid 65532). Declared explicitly so it is visible
# rather than inherited.
USER nonroot:nonroot

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=3 \
    CMD ["/api", "-healthcheck"]

ENTRYPOINT ["/api"]

# ---------------------------------------------------------------------------
# runtime — migrate
# ---------------------------------------------------------------------------
# A separate target so the migration job carries only the migrate binary. It runs
# to completion and exits, which is why it has no healthcheck.
FROM gcr.io/distroless/static-debian12:nonroot AS migrate

COPY --from=build /out/migrate /migrate

USER nonroot:nonroot

ENTRYPOINT ["/migrate"]
CMD ["up"]
