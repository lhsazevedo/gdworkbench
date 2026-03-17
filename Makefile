.PHONY: build clean test install run help

# Binary name
BINARY_NAME=gdworkbench

# Build directory
BUILD_DIR=.

# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOGET=$(GOCMD) get
GOMOD=$(GOCMD) mod

# Main package path
MAIN_PATH=./cmd/gdworkbench

# Source package patterns (excludes ref/, examples/, tmp/, etc.)
SRC_PKGS=./cmd/... ./internal/...

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-15s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build the binary
	$(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME) $(MAIN_PATH)

clean: ## Remove build artifacts
	$(GOCLEAN)
	rm -f $(BUILD_DIR)/$(BINARY_NAME)

test: ## Run tests
	$(GOTEST) -v ./internal/... ./cmd/...

run: build ## Build and run the application
	./$(BINARY_NAME)

install: ## Install the binary to $GOPATH/bin
	$(GOCMD) install $(MAIN_PATH)

deps: ## Download dependencies
	$(GOMOD) download
	$(GOMOD) tidy

fmt: ## Format Go code
	$(GOCMD) fmt $(SRC_PKGS)

vet: ## Run go vet
	$(GOCMD) vet $(SRC_PKGS)

all: clean build ## Clean and build

