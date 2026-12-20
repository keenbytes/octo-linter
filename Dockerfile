# The images are pinned to digests, so that a build of the same commit gives the same image. Dependabot updates them.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

# Set by buildx to the platform of the image, e.g. linux/arm64. The binary is cross-compiled for it on the platform of
# the builder, so building for other platforms needs no emulation.
ARG TARGETOS
ARG TARGETARCH
# The version shown by 'octo-linter version', e.g. v3.12.1. When empty, the version in the code is used.
ARG VERSION=""

WORKDIR /go/src/octo-linter

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go generate ./... && \
    ldflags="-s -w" && \
    if [ -n "$VERSION" ]; then ldflags="$ldflags -X main.VERSION=${VERSION#v}"; fi && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "$ldflags" \
      -o /out/octo-linter ./cmd/octo-linter

# Alpine, and not scratch, because the GitHub Action runs the linter with /bin/sh. It has CA certificates for
# downloading external actions.
FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

LABEL org.opencontainers.image.title="octo-linter" \
      org.opencontainers.image.description="Linter for GitHub Actions workflows and actions" \
      org.opencontainers.image.source="https://github.com/keenbytes/octo-linter" \
      org.opencontainers.image.licenses="BSD-2-Clause"

COPY --from=builder /out/octo-linter /bin/octo-linter

WORKDIR /bin
ENTRYPOINT ["/bin/octo-linter"]
