# syntax=docker/dockerfile:1

FROM --platform=$TARGETPLATFORM golang:1.26-bookworm AS builder

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown

RUN apt-get update && apt-get install -y --no-install-recommends build-essential git ca-certificates && rm -rf /var/lib/apt/lists/*

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=1 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -buildvcs=false \
    -ldflags="-s -w -X 'main.Version=${VERSION}' -X 'main.Commit=${COMMIT}' -X 'main.BuildDate=${BUILD_DATE}'" \
    -o /out/CLIProxyAPI ./cmd/server

RUN cd local/promptinject && \
    CGO_ENABLED=1 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -buildmode=c-shared -trimpath \
    -o "/out/plugins/${TARGETOS}/${TARGETARCH}/prompt-inject.so" . && \
    rm -f "/out/plugins/${TARGETOS}/${TARGETARCH}/prompt-inject.h"

FROM --platform=$TARGETPLATFORM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates tzdata libgcc-s1 && rm -rf /var/lib/apt/lists/*

WORKDIR /CLIProxyAPI

COPY --from=builder /out/CLIProxyAPI ./CLIProxyAPI
COPY --from=builder /out/plugins ./plugins

EXPOSE 8317

ENV TZ=Asia/Shanghai

CMD ["./CLIProxyAPI"]
