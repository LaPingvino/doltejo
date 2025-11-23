# Doltejo Makefile
# Build automation for the database collaboration platform

.PHONY: help build run test clean install-deps docker-build docker-run setup dev lint fmt vet

# Default target
help: ## Show this help message
	@echo "Doltejo - Database Collaboration Platform"
	@echo ""
	@echo "Available targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'

# Variables
BINARY_NAME=doltejo
BUILD_DIR=build
MAIN_PATH=./cmd/doltejo
DOCKER_IMAGE=doltejo
DOCKER_TAG=latest

# Build the application
build: ## Build the Doltejo binary
	@echo "🔨 Building Doltejo..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 go build -o $(BUILD_DIR)/$(BINARY_NAME) $(MAIN_PATH)
	@echo "✅ Build complete: $(BUILD_DIR)/$(BINARY_NAME)"

# Build for production with optimizations
build-prod: ## Build optimized production binary
	@echo "🚀 Building production binary..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 go build -ldflags="-w -s" -o $(BUILD_DIR)/$(BINARY_NAME) $(MAIN_PATH)
	@echo "✅ Production build complete"

# Run the application
run: build ## Build and run Doltejo
	@echo "🌐 Starting Doltejo..."
	@./$(BUILD_DIR)/$(BINARY_NAME)

# Run in development mode with auto-reload
dev: ## Run in development mode with auto-reload (requires air)
	@echo "🔧 Starting Doltejo in development mode..."
	@if command -v air > /dev/null; then \
		air; \
	else \
		echo "❌ Air not found. Install with: go install github.com/cosmtrek/air@latest"; \
		echo "💡 Or run 'make run' for basic execution"; \
	fi

# Test the application
test: ## Run all tests
	@echo "🧪 Running tests..."
	go test -v ./...
	@echo "✅ Tests complete"

# Test with coverage
test-coverage: ## Run tests with coverage report
	@echo "📊 Running tests with coverage..."
	go test -v -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "✅ Coverage report generated: coverage.html"

# Install Go dependencies
install-deps: ## Install Go dependencies
	@echo "📦 Installing Go dependencies..."
	go mod download
	go mod tidy
	@echo "✅ Dependencies installed"

# Install development tools
install-dev-tools: ## Install development tools
	@echo "🛠️  Installing development tools..."
	go install github.com/cosmtrek/air@latest
	go install golang.org/x/tools/cmd/goimports@latest
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@echo "✅ Development tools installed"

# Setup development environment
setup: install-deps install-dev-tools ## Setup complete development environment
	@echo "🏗️  Setting up development environment..."
	@if [ ! -f .env ]; then \
		cp .env.example .env; \
		echo "📝 Created .env from .env.example"; \
	fi
	@mkdir -p data/databases data/logs
	@echo "✅ Development environment ready"

# Check if Dolt is installed
check-dolt: ## Check if Dolt is installed
	@echo "🔍 Checking Dolt installation..."
	@if command -v dolt > /dev/null; then \
		echo "✅ Dolt found: $$(dolt version)"; \
	else \
		echo "❌ Dolt not found. Please install Dolt:"; \
		echo "   curl -L https://github.com/dolthub/dolt/releases/latest/download/install.sh | bash"; \
	fi

# Linting and formatting
lint: ## Run linter
	@echo "🔍 Running linter..."
	@if command -v golangci-lint > /dev/null; then \
		golangci-lint run; \
	else \
		echo "❌ golangci-lint not found. Install with: make install-dev-tools"; \
	fi

fmt: ## Format Go code
	@echo "✨ Formatting code..."
	gofmt -s -w .
	@if command -v goimports > /dev/null; then \
		goimports -w .; \
	fi
	@echo "✅ Code formatted"

vet: ## Run go vet
	@echo "🔍 Running go vet..."
	go vet ./...
	@echo "✅ Vet complete"

# Docker operations
docker-build: ## Build Docker image
	@echo "🐳 Building Docker image..."
	docker build -t $(DOCKER_IMAGE):$(DOCKER_TAG) .
	@echo "✅ Docker image built: $(DOCKER_IMAGE):$(DOCKER_TAG)"

docker-run: docker-build ## Build and run Docker container
	@echo "🐳 Running Docker container..."
	docker run -p 3000:3000 \
		-v $(PWD)/data:/app/data \
		-e JWT_SECRET=docker-development-secret \
		--name doltejo \
		--rm \
		$(DOCKER_IMAGE):$(DOCKER_TAG)

docker-stop: ## Stop Docker container
	@echo "🛑 Stopping Docker container..."
	docker stop doltejo || true

docker-clean: ## Clean Docker artifacts
	@echo "🧹 Cleaning Docker artifacts..."
	docker stop doltejo || true
	docker rm doltejo || true
	docker rmi $(DOCKER_IMAGE):$(DOCKER_TAG) || true

# Database operations
init-db: ## Initialize application database
	@echo "🗄️  Initializing application database..."
	@mkdir -p data
	@echo "✅ Database directory ready"

reset-db: ## Reset application database (DESTRUCTIVE)
	@echo "⚠️  Resetting application database..."
	@read -p "Are you sure? This will delete all data (y/N): " confirm && \
	if [ "$$confirm" = "y" ] || [ "$$confirm" = "Y" ]; then \
		rm -rf data/doltejo.db; \
		echo "✅ Database reset complete"; \
	else \
		echo "❌ Database reset cancelled"; \
	fi

# Backup and restore
backup: ## Create backup of application data
	@echo "💾 Creating backup..."
	@mkdir -p backups
	@timestamp=$$(date +%Y%m%d-%H%M%S); \
	tar -czf backups/doltejo-backup-$$timestamp.tar.gz data/; \
	echo "✅ Backup created: backups/doltejo-backup-$$timestamp.tar.gz"

# Clean build artifacts
clean: ## Clean build artifacts
	@echo "🧹 Cleaning build artifacts..."
	rm -rf $(BUILD_DIR)
	rm -f coverage.out coverage.html
	rm -rf dist/
	@echo "✅ Clean complete"

# Production deployment helpers
deploy-check: check-dolt lint test ## Run pre-deployment checks
	@echo "🚀 Pre-deployment checks complete"

# Generate build info
build-info: ## Display build information
	@echo "📋 Build Information:"
	@echo "  Go version: $$(go version)"
	@echo "  Git commit: $$(git rev-parse --short HEAD 2>/dev/null || echo 'unknown')"
	@echo "  Build time: $$(date)"
	@echo "  Dolt version: $$(dolt version 2>/dev/null || echo 'not installed')"

# Full workflow for new developers
quickstart: setup check-dolt build run ## Complete quickstart for new developers

# Release preparation
release-prep: clean fmt lint test build-prod ## Prepare for release
	@echo "🎉 Release preparation complete"

# Show project status
status: ## Show project status
	@echo "📊 Doltejo Status:"
	@echo "  Binary exists: $$(if [ -f $(BUILD_DIR)/$(BINARY_NAME) ]; then echo '✅ Yes'; else echo '❌ No'; fi)"
	@echo "  Data directory: $$(if [ -d data ]; then echo '✅ Exists'; else echo '❌ Missing'; fi)"
	@echo "  Environment file: $$(if [ -f .env ]; then echo '✅ Exists'; else echo '❌ Missing'; fi)"
	@echo "  Dolt installed: $$(if command -v dolt > /dev/null; then echo '✅ Yes'; else echo '❌ No'; fi)"
