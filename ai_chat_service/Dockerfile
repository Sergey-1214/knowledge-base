FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -o /out/ai-chat-service \
    ./cmd/ai_chat_service

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app

COPY --from=builder /out/ai-chat-service /app/ai-chat-service
COPY --from=builder /src/config /app/config

EXPOSE 8083

ENTRYPOINT ["/app/ai-chat-service"]
