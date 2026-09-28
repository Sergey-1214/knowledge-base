FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/document-service ./cmd/document-service

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app

COPY --from=builder /out/document-service /app/document-service
COPY --from=builder /src/configs/config.yml /app/configs/config.yml

EXPOSE 8080

ENTRYPOINT ["/app/document-service"]
