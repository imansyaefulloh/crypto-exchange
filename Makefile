# Run "make" to list the commands.

# Pinned here, so every machine and CI use the same versions. "go run" downloads
# and caches them, so nothing has to be installed first.
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
BUF           := go run github.com/bufbuild/buf/cmd/buf@v1.76.0
SQLC          := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
GOOSE         := go run github.com/pressly/goose/v3/cmd/goose@v3.30.2
GOVULNCHECK   := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0

# Local address of the API. Override it with: make run HTTP_ADDR=127.0.0.1:9000
HTTP_ADDR ?= 127.0.0.1:8080

# For local development only. Real passwords never belong in this repository.
OWNER_DATABASE_URL ?= postgres://exchange:local-only@127.0.0.1:5432/exchange?sslmode=disable
DATABASE_URL ?= postgres://exchange_app:local-only@127.0.0.1:5432/exchange?sslmode=disable

IMAGE_PREFIX ?= crypto-exchange
VERSION ?= local
SOURCE_URL ?=
# The labels tell where an image comes from, and which ones on a server are ours.
BUILD_IMAGE = docker build -q --label org.opencontainers.image.title=crypto-exchange \
	--label org.opencontainers.image.revision=$(VERSION) --label org.opencontainers.image.source=$(SOURCE_URL) \
	-t $(IMAGE_PREFIX)

COMPOSE := docker compose -f deploy/compose.yml

.DEFAULT_GOAL := help
.PHONY: help generate dev dev-obs down admin migrate run test test-integration test-coverage test-million test-crash test-e2e load bench lint lint-code lint-vulns lint-web lint-deploy images push-images build

help: ## List the commands
	@awk -F ':.*## ' '/^[a-z-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

generate: ## Rebuild the code in gen/ after changing a query or message
	$(BUF) lint
	$(BUF) generate
	$(SQLC) generate

dev: ## Start everything, then open http://localhost:3000 (other port: make dev API_PORT=18080)
	$(COMPOSE) up --build -d --wait

dev-obs: export TRACE_URL := http://alloy:4318/v1/traces
dev-obs: ## Like dev, plus Grafana on http://localhost:3001 (admin, local-only)
	$(COMPOSE) --profile observability up --build -d --wait

down: ## Stop everything and keep the data
	$(COMPOSE) --profile observability down

admin: ## Make a user an admin: make admin EMAIL=ana@example.com
	$(COMPOSE) run --rm --build admin "$(EMAIL)"

migrate: ## Apply new database migrations to the local database
	$(GOOSE) -dir db/migrations postgres "$(OWNER_DATABASE_URL)" up
	APP_DATABASE_PASSWORD=local-only $(GOOSE) -no-versioning -dir db/login postgres "$(OWNER_DATABASE_URL)" up

run: ## Run the API on this machine
	HTTP_ADDR=$(HTTP_ADDR) GRPC_ADDR=127.0.0.1:9001 METRICS_ADDR=127.0.0.1:9100 PUBLIC_URL=http://localhost:5173 \
	REDIS_ADDR=127.0.0.1:6379 KAFKA_BROKERS=localhost:9094 \
	ENGINE_ADDR=localhost:9000 SIMULATOR_ADDR=localhost:9002 SERVICE_TOKEN=local-only DATABASE_URL="$(DATABASE_URL)" go run ./cmd/api

test: ## Run the unit tests, with the race detector for Go
	go test -race ./...
	npm --prefix web test -- --run

test-integration: ## Run all tests, including those that need Docker
	go test -race -tags=integration ./...

test-coverage: ## Run the same tests, and fail when too little code is covered
	go test -race -tags=integration -coverpkg=./internal/... -coverprofile=coverage.out ./...
	awk -f scripts/coverage.awk coverage.out

CRASH_RUNS ?= 1

test-million: ## Check every rule after each of 1,000,000 random commands
	RANDOM_COMMANDS=1000000 go test ./internal/engine -run Million -v -timeout 30m

test-crash: ## Kill the engine and the worker at random moments (repeat: CRASH_RUNS=20)
	go test -tags=integration ./internal/crashtest -run Crash -count=$(CRASH_RUNS) -v -timeout 30m

# The same seed gives the same random price moves.
test-e2e: export SIMULATION_SEED := 7
test-e2e: dev ## Start everything and test it in a real browser
	npm --prefix web run test:e2e

load: ## Send orders to a running exchange: make load RATE=100 DURATION=5m
	go run ./cmd/loadtest -rate $(or $(RATE),100) -duration $(or $(DURATION),1m) $(LOAD_FLAGS)

bench: ## Measure how fast the engine is
	go test ./internal/engine -run "^$$" -bench . -benchtime 2s

lint: lint-code lint-vulns lint-web lint-deploy ## Check code style and known vulnerabilities

lint-code:
	$(GOLANGCI_LINT) run ./...

lint-vulns:
	$(GOVULNCHECK) ./...

lint-web:
	npm --prefix web run lint

lint-deploy:
	scripts/check-prod.sh

images: ## Build all images: make images IMAGE_PREFIX=name VERSION=id
	for s in api engine worker simulator admin; do $(BUILD_IMAGE)-$$s:$(VERSION) --target service --build-arg SERVICE=$$s -f deploy/Dockerfile . || exit 1; done
	$(BUILD_IMAGE)-migrate:$(VERSION) --target migrate -f deploy/Dockerfile .
	$(BUILD_IMAGE)-web:$(VERSION) web

push-images: ## Publish the images of "make images". GitHub Actions does this
	for s in api engine worker simulator admin migrate web; do scripts/push-image.sh $(IMAGE_PREFIX)-$$s:$(VERSION) || exit 1; done

build: ## Build the programs and the website
	go build -o bin/ ./cmd/...
	npm --prefix web run build
