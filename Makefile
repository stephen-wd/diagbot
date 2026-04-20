.DEFAULT_GOAL := help

APP_NAME := diagbot
BIN_DIR := bin
WEB_DIR := web
EMBED_DIR := internal/ui/static
GO_PACKAGES := ./...
OLLAMA_BASE_URL ?= http://localhost:11434/v1
OLLAMA_API_KEY ?= ollama
OLLAMA_MODEL ?= gemma4:latest
OLLAMA_TIMEOUT_SECONDS ?= 90

.PHONY: help web-install web-dev web-build dev-ui dev-api dev-api-ollama run build test fmt clean clean-ui clean-data

help:
	@printf "\nDiagBot targets\n\n"
	@printf "  make web-install  Install frontend dependencies\n"
	@printf "  make web-dev      Run the SvelteKit dev server\n"
	@printf "  make dev-ui       Alias for web-dev\n"
	@printf "  make dev-api      Run the Go API for local development\n"
	@printf "  make dev-api-ollama  Run the Go API against local Ollama using $(OLLAMA_MODEL)\n"
	@printf "  make run          Run the Go API using embedded frontend assets\n"
	@printf "  make web-build    Build the CSR app into $(EMBED_DIR)\n"
	@printf "  make build        Build frontend assets and compile $(BIN_DIR)/$(APP_NAME)\n"
	@printf "  make test         Run Go tests\n"
	@printf "  make fmt          Format Go files with gofmt\n"
	@printf "  make clean-ui     Remove generated embedded UI assets\n"
	@printf "  make clean-data   Remove local persisted application state\n"
	@printf "  make clean        Remove build outputs and generated UI assets\n\n"

web-install:
	npm --prefix $(WEB_DIR) install

web-dev:
	npm --prefix $(WEB_DIR) run dev

dev-ui: web-dev

dev-api:
	go run ./cmd/api

dev-api-ollama:
	AI_BASE_URL=$(OLLAMA_BASE_URL) AI_API_KEY=$(OLLAMA_API_KEY) AI_MODEL=$(OLLAMA_MODEL) AI_TIMEOUT_SECONDS=$(OLLAMA_TIMEOUT_SECONDS) go run ./cmd/api

run:
	go run ./cmd/api

web-build:
	npm --prefix $(WEB_DIR) run build

build: web-build
	mkdir -p $(BIN_DIR)
	go build -buildvcs=false -o $(BIN_DIR)/$(APP_NAME) ./cmd/api

test:
	go test $(GO_PACKAGES)

fmt:
	gofmt -w $(shell find cmd internal -name '*.go' -type f)

clean-ui:
	find $(EMBED_DIR) -mindepth 1 ! -name '.keep' -exec rm -rf {} +

clean-data:
	rm -rf .data

clean: clean-ui clean-data
	rm -rf $(BIN_DIR)
