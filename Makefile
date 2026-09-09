# Makefile for flag-edge
# Simple build and test commands for the feature flag service

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "v0.0.0-dev")
BINARY := flag-edge
GOFILES := $(shell find . -name '*.go' -not -path './vendor/*' -not -path './.git/*')
PKGS := $(shell go list ./... | grep -v /vendor/)

.PHONY: all build test run clean fmt vet help

all: build

build:
	@echo "Building $(BINARY) version $(VERSION)..."
	@go build -ldflags="-X main.Version=$(VERSION)" -o $(BINARY) .
	@echo "Built: ./$(BINARY)"

test:
	@echo "Running tests..."
	@go test -v ./...

test-short:
	@echo "Running short tests..."
	@go test -short ./...

run: build
	@echo "Starting $(BINARY)..."
	@./$(BINARY)

run-dev: build
	@echo "Starting $(BINARY) in dev mode..."
	@FLAGEDGE_API_KEY=dev-key-2026 PORT=8080 ./$(BINARY)

clean:
	@echo "Cleaning..."
	@rm -f $(BINARY)
	@go clean -testcache

fmt:
	@echo "Formatting code..."
	@go fmt ./...

vet:
	@echo "Vetting code..."
	@go vet ./...

# Help target
help:
	@echo "Available targets:"
	@echo "  all         - Build the binary (default)"
	@echo "  build       - Build the binary"
	@echo "  test        - Run all tests"
	@echo "  test-short  - Run short tests"
	@echo "  run         - Build and run the server"
	@echo "  run-dev     - Run with dev settings (API key + port)"
	@echo "  clean       - Remove binary and test cache"
	@echo "  fmt         - Format Go code"
	@echo "  vet         - Run Go vet"
	@echo "  help        - Show this help"