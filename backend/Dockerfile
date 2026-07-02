# Stage 1: Build
FROM golang:1.25-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git gcc musl-dev

WORKDIR /app

# Pre-fetch dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build
COPY . .
RUN CGO_ENABLED=1 GOOS=linux go build -o main cmd/api/main.go

# Stage 2: Runtime
FROM alpine:3.21

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/main .
# Copy invites.json if needed
COPY invites.json .

# Expose port
EXPOSE 8080

# Run binary
CMD ["./main"]