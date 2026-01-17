.PHONY: build install clean test dev deps

# Build output directory
BIN_DIR := bin

# Binary names
DAEMON := ctxd
CLI := ctx

# Go build flags
LDFLAGS := -s -w

# Default target
all: build

# Install dependencies
deps:
	go mod tidy

# Build both binaries
build: deps
	@mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(DAEMON) ./cmd/ctxd
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(CLI) ./cmd/ctx

# Build for current platform with debug symbols
dev: deps
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(DAEMON) ./cmd/ctxd
	go build -o $(BIN_DIR)/$(CLI) ./cmd/ctx

# Install to GOPATH/bin
install: deps
	go install ./cmd/ctxd
	go install ./cmd/ctx

# Run tests
test:
	go test -v ./...

# Clean build artifacts
clean:
	rm -rf $(BIN_DIR)
	go clean

# Run the daemon in foreground
run: dev
	./$(BIN_DIR)/$(DAEMON)

# Format code
fmt:
	go fmt ./...

# Lint code
lint:
	golangci-lint run

# Cross-compile for all platforms
release: deps
	@mkdir -p $(BIN_DIR)
	# Linux
	GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(DAEMON)-linux-amd64 ./cmd/ctxd
	GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(CLI)-linux-amd64 ./cmd/ctx
	GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(DAEMON)-linux-arm64 ./cmd/ctxd
	GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(CLI)-linux-arm64 ./cmd/ctx
	# macOS
	GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(DAEMON)-darwin-amd64 ./cmd/ctxd
	GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(CLI)-darwin-amd64 ./cmd/ctx
	GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(DAEMON)-darwin-arm64 ./cmd/ctxd
	GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(CLI)-darwin-arm64 ./cmd/ctx
	# Windows
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(DAEMON)-windows-amd64.exe ./cmd/ctxd
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(CLI)-windows-amd64.exe ./cmd/ctx

# Show help
help:
	@echo "Available targets:"
	@echo "  build    - Build both binaries"
	@echo "  dev      - Build with debug symbols"
	@echo "  install  - Install to GOPATH/bin"
	@echo "  test     - Run tests"
	@echo "  clean    - Clean build artifacts"
	@echo "  run      - Run the daemon"
	@echo "  deps     - Install dependencies"
	@echo "  fmt      - Format code"
	@echo "  lint     - Lint code"
	@echo "  release  - Cross-compile for all platforms"
