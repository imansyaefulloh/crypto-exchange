# Run "make" to list the commands.

# Pinned here, so every machine and CI use the same versions. "go run" downloads
# and caches them, so nothing has to be installed first.
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK   := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0

# Local address of the API. Override it with: make run HTTP_ADDR=127.0.0.1:9000
HTTP_ADDR ?= 127.0.0.1:8080

# For local development only. Real passwords never belong in this repository.
DATABASE_URL ?= postgres://exchange:local-only@127.0.0.1:5432/exchange?sslmode=disable

.DEFAULT_GOAL := help
.PHONY: help run test test-integration lint lint-code lint-vulns build

help: ## List the commands
	@awk -F ':.*## ' '/^[a-z-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

run: ## Run the API on this machine
	HTTP_ADDR=$(HTTP_ADDR) DATABASE_URL="$(DATABASE_URL)" go run ./cmd/api

test: ## Run the unit tests with the race detector
	go test -race ./...

test-integration: ## Run all tests, including those that need Docker
	go test -race -tags=integration ./...

lint: lint-code lint-vulns ## Check code style and known vulnerabilities

lint-code:
	$(GOLANGCI_LINT) run ./...

lint-vulns:
	$(GOVULNCHECK) ./...

build: ## Build the programs into bin/
	go build -o bin/ ./cmd/...
