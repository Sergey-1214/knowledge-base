FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /subscription-service ./cmd/subscription_service
FROM alpine:3.23
RUN addgroup -S app && adduser -S -G app app
COPY --from=build /subscription-service /usr/local/bin/subscription-service
USER app
EXPOSE 50052
HEALTHCHECK --interval=10s --timeout=5s --retries=3 CMD ["subscription-service", "-healthcheck"]
ENTRYPOINT ["subscription-service"]
