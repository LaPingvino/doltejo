# Multi-stage build for Doltejo
FROM golang:1.21-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Set working directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=1 GOOS=linux go build -a -installsuffix cgo -o doltejo ./cmd/doltejo

# Final stage
FROM alpine:latest

# Install runtime dependencies including Dolt
RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    sqlite \
    curl \
    bash \
    && rm -rf /var/cache/apk/*

# Install Dolt
RUN curl -L https://github.com/dolthub/dolt/releases/latest/download/install.sh | bash \
    && mv bin/dolt /usr/local/bin/dolt \
    && rm -rf bin

# Create app user
RUN addgroup -g 1001 -S doltejo && \
    adduser -u 1001 -S doltejo -G doltejo

# Set working directory
WORKDIR /app

# Copy binary from builder stage
COPY --from=builder /app/doltejo .

# Copy web assets
COPY --from=builder /app/web ./web

# Create data directories
RUN mkdir -p data/databases data/logs && \
    chown -R doltejo:doltejo /app

# Switch to non-root user
USER doltejo

# Expose port
EXPOSE 3000

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD curl -f http://localhost:3000/ || exit 1

# Set default environment variables
ENV GIN_MODE=release \
    PORT=3000 \
    DATABASE_PATH=./data/doltejo.db \
    DOLT_DATA_PATH=./data/databases

# Run the application
CMD ["./doltejo"]
