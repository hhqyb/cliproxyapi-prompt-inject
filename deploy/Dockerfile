# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS builder

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    gcc-aarch64-linux-gnu \
    libc6-dev-arm64-cross \
    git \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN case "$TARGETARCH" in \
    amd64) printf 'gcc' > /tmp/cc ;; \
    arm64) printf 'aarch64-linux-gnu-gcc' > /tmp/cc ;; \
    *) echo "unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac

RUN CC="$(cat /tmp/cc)" CGO_ENABLED=1 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -buildvcs=false \
    -ldflags="-s -w -X 'main.Version=${VERSION}' -X 'main.Commit=${COMMIT}' -X 'main.BuildDate=${BUILD_DATE}'" \
    -o /out/CLIProxyAPI ./cmd/server

RUN cd local/promptinject && \
    CC="$(cat /tmp/cc)" CGO_ENABLED=1 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -buildmode=c-shared -trimpath \
    -o "/out/plugins/${TARGETOS}/${TARGETARCH}/prompt-inject.so" . && \
    rm -f "/out/plugins/${TARGETOS}/${TARGETARCH}/prompt-inject.h"

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates tzdata libgcc-s1 && rm -rf /var/lib/apt/lists/*

WORKDIR /CLIProxyAPI

COPY --from=builder /out/CLIProxyAPI ./CLIProxyAPI
COPY --from=builder /out/plugins ./plugins

EXPOSE 8317

ENV TZ=Asia/Shanghai

CMD ["./CLIProxyAPI"]
