FROM golang:1.27-alpine

WORKDIR /app/auth_service

COPY subscription_service/go.mod ../subscription_service/go.mod
COPY auth_service/go.mod auth_service/go.sum ./

RUN go mod download

COPY subscription_service/gen ../subscription_service/gen
COPY subscription_service/quota ../subscription_service/quota
COPY auth_service/ ./

RUN go build -o auth-service ./cmd/auth_service

CMD ["./auth-service"]
