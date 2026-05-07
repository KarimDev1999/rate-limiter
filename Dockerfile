FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o bin/rate-limiter ./cmd/server

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /app/bin/rate-limiter .
COPY --from=builder /app/config/config.yaml config/
EXPOSE 8081 50051
CMD ["./rate-limiter"]
