# ─────────────────────────────────────────────────────────────────────────────
# Starter Go API — Makefile
# ─────────────────────────────────────────────────────────────────────────────

APP_NAME      := starter-go
BIN_DIR       := bin
BIN           := $(BIN_DIR)/$(APP_NAME)
CMD           := ./cmd/api
PKG           := ./...

# Build metadata
VERSION       ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS       := -s -w -X main.version=$(VERSION)
GOFLAGS       := -trimpath

# Docker
DOCKER_IMAGE  ?= $(APP_NAME):$(VERSION)
DOCKERFILE    := docker/Dockerfile
COMPOSE       ?= docker compose --env-file envs/.env

# Tools
SWAG          := go run github.com/swaggo/swag/cmd/swag@v1.16.6
LINT          := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0

.DEFAULT_GOAL := help

# ─────────────────────────────────────────────────────────────────────────────
# Help
# ─────────────────────────────────────────────────────────────────────────────
.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n\nTargets:\n"} \
		/^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2 } \
		/^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) }' $(MAKEFILE_LIST)

##@ Development

.PHONY: tidy
tidy: ## Run go mod tidy
	go mod tidy

.PHONY: fmt
fmt: ## gofmt the codebase
	gofmt -s -w .

.PHONY: vet
vet: ## go vet
	go vet $(PKG)

.PHONY: lint
lint: ## golangci-lint (requires the binary on PATH)
	$(LINT) run

.PHONY: test
test: ## Run unit tests with -race
	go test -race -count=1 $(PKG)

.PHONY: cover
cover: ## Test with coverage report
	go test -race -count=1 -coverprofile=coverage.out $(PKG)
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report -> coverage.html"

##@ Build & run

.PHONY: build
build: ## Build the static binary into bin/
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BIN) $(CMD)
	@echo "Built $(BIN) ($(VERSION))"

.PHONY: run
run: ## Run the API locally (uses envs/.env)
	go run $(CMD)

.PHONY: dev
dev: ## Hot reload via 'air' (auto-installs if missing)
	go run github.com/air-verse/air@v1.69.0

.PHONY: clean
clean: ## Remove build artefacts
	rm -rf $(BIN_DIR) coverage.out coverage.html

##@ Swagger

.PHONY: swag-install
swag-install: ## Install the swag CLI
	go install github.com/swaggo/swag/cmd/swag@v1.16.6

.PHONY: swag
swag: ## Generate Swagger docs into docs/
	$(SWAG) init -g cmd/api/main.go -o docs --parseDependency --parseInternal

##@ Docker

.PHONY: docker-build
docker-build: ## Build Docker image
	docker build -f $(DOCKERFILE) --build-arg VERSION=$(VERSION) -t $(DOCKER_IMAGE) .

.PHONY: docker-run
docker-run: ## Run the Docker image with envs/.env mounted
	docker run --rm -p 4000:4000 \
		--env-file envs/.env \
		--name $(APP_NAME) \
		$(DOCKER_IMAGE)

##@ Compose

.PHONY: up
up: ## Start the full stack (postgres + redis + minio + api)
	$(COMPOSE) up -d --build

.PHONY: up-deps
up-deps: ## Start only the dependencies (postgres + redis + minio)
	$(COMPOSE) up -d --build postgres redis minio

.PHONY: down
down: ## Stop the stack
	$(COMPOSE) down

.PHONY: down-volumes
down-volumes: ## Stop the stack and remove volumes (WIPES DATA)
	$(COMPOSE) down -v

.PHONY: logs
logs: ## Tail logs for all services
	$(COMPOSE) logs -f --tail=200

.PHONY: ps
ps: ## Show running services
	$(COMPOSE) ps

.PHONY: tools swagger swagger-check fmt-check check test-integration vuln migrate-up
tools: ## Install pinned development tools
	go install github.com/swaggo/swag/cmd/swag@v1.16.6
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
	go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
	go install github.com/air-verse/air@v1.69.0

swagger: swag ## Generate Swagger 2.0 documentation

swagger-check: ## Compare generated Swagger assets without altering the worktree
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; $(SWAG) init -g cmd/api/main.go -o "$$tmp/docs" --parseDependency --parseInternal >/dev/null && diff -ru docs "$$tmp/docs"

fmt-check: ## Verify Go formatting
	@test -z "$$(gofmt -l $$(find cmd internal pkg docs -name '*.go'))"

check: fmt-check vet lint test swagger-check build ## Run local verification

test-integration: ## Run PostgreSQL tests (explicit TEST_DATABASE_URL ending in _test)
	go test -race -tags=integration -count=1 ./internal/modules/user

vuln: ## Check reachable Go vulnerabilities
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

migrate-up: ## Apply the existing idempotent GORM schema setup explicitly
	go run ./cmd/migrate
