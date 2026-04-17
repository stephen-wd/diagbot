.DEFAULT_GOAL := help

APP_NAME := diagbot
BIN_DIR := bin
WEB_DIR := web
EMBED_DIR := internal/ui/static
GO_PACKAGES := ./...

.PHONY: help web-install web-dev web-build dev-ui dev-api run build test fmt clean clean-ui clean-data

help:
	@printf "\nDiagBot targets\n\n"
	@printf "  make web-install  Install frontend dependencies\n"
	@printf "  make web-dev      Run the SvelteKit dev server\n"
	@printf "  make dev-ui       Alias for web-dev\n"
	@printf "  make dev-api      Run the Go API for local development\n"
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

run:
	go run ./cmd/api

web-build:
	npm --prefix $(WEB_DIR) run build

build: web-build
	mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(APP_NAME) ./cmd/api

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
