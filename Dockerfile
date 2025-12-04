# Build stage
FROM golang:1.23.11 AS builder

WORKDIR /app

COPY app/go.mod app/go.sum* ./
RUN go mod download

COPY app/ ./

RUN go build -o clinic-queue .

# Run stage
FROM debian:stable-slim

WORKDIR /app

COPY --from=builder /app/clinic-queue .

ENV PORT=8080

EXPOSE 8080

CMD ["./clinic-queue"]
