FROM golang:1.24-alpine AS build

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG MINIO_VERSION
ARG MC_VERSION

RUN apk add --no-cache git

WORKDIR /src

RUN git clone --branch "${MINIO_VERSION}" --depth 1 https://github.com/minio/minio.git minio

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    set -eux; \
    cd minio; \
    downloaded=false; \
    for attempt in 1 2 3; do \
      if go mod download; then downloaded=true; break; fi; \
      sleep 5; \
    done; \
    test "${downloaded}" = true; \
    CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
      go build -tags kqueue -trimpath \
      -ldflags "$(go run buildscripts/gen-ldflags.go)" \
      -o /out/minio .

RUN git clone --branch "${MC_VERSION}" --depth 1 https://github.com/minio/mc.git mc

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    set -eux; \
    cd mc; \
    downloaded=false; \
    for attempt in 1 2 3; do \
      if go mod download; then downloaded=true; break; fi; \
      sleep 5; \
    done; \
    test "${downloaded}" = true; \
    CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
      go build -tags kqueue -trimpath \
      -ldflags "$(go run buildscripts/gen-ldflags.go)" \
      -o /out/mc .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates

ENV MC_CONFIG_DIR=/tmp/.mc

COPY --from=build /out/minio /usr/local/bin/minio
COPY --from=build /out/mc /usr/local/bin/mc

EXPOSE 9000 9001
VOLUME ["/data"]

ENTRYPOINT ["minio"]
