FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/api-gateway ./cmd/api_gateway

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder /out/api-gateway /app/api-gateway
COPY config/config.yaml /app/config/config.yaml

EXPOSE 8080
ENTRYPOINT ["/app/api-gateway"]
