FROM golang:1.27-alpine AS builder

WORKDIR /src/documents_service

COPY subscription_service/go.mod ../subscription_service/go.mod
COPY documents_service/go.mod documents_service/go.sum ./
RUN go mod download

COPY subscription_service/gen ../subscription_service/gen
COPY subscription_service/quota ../subscription_service/quota
COPY documents_service/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/document-service ./cmd/document-service

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app

COPY --from=builder /out/document-service /app/document-service
COPY --from=builder /src/documents_service/configs/config.yml /app/configs/config.yml

EXPOSE 8080

ENTRYPOINT ["/app/document-service"]
