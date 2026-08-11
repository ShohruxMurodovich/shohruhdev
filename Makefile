# shohruhdev.uz — single entrypoint for every task.
#
# `--project-directory .` matters: it makes every relative path inside the
# compose file resolve against the repo root instead of deploy/compose/, so
# build contexts read `./apps/api` rather than `../../apps/api`.

SHELL         := /bin/bash
.DEFAULT_GOAL := help

# No .ONESHELL. macOS ships GNU Make 3.81, which predates it and ignores it
# silently — so relying on it produces recipes that work for whoever has a newer
# Make and break for everyone else. Every multi-line recipe here is joined with
# backslash continuations instead, which works on all versions.

COMPOSE_FILE  := deploy/compose/docker-compose.yml
COMPOSE_PROD  := deploy/compose/docker-compose.prod.yml
COMPOSE       := docker compose --project-directory . -f $(COMPOSE_FILE)
COMPOSE_ALL   := $(COMPOSE) -f $(COMPOSE_PROD)

API_DIR       := apps/api
WEB_DIR       := apps/web

# Load .env so recipes can reference API_PORT etc. Silent if absent.
-include .env
export

API_PORT      ?= 8080
WEB_PORT      ?= 3000

CYAN  := \033[36m
BOLD  := \033[1m
DIM   := \033[2m
RESET := \033[0m

##@ General

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "\n$(BOLD)shohruhdev.uz$(RESET)\n"} \
	/^[a-zA-Z_0-9-]+:.*?##/ { printf "  $(CYAN)%-22s$(RESET) %s\n", $$1, $$2 } \
	/^##@/ { printf "\n$(BOLD)%s$(RESET)\n", substr($$0, 5) }' $(MAKEFILE_LIST)
	@echo ""

.PHONY: setup
setup: ## First-time setup: .env, pnpm install, go mod download
	@if [ ! -f .env ]; then cp .env.example .env; echo "→ created .env from template"; \
	else echo "→ .env already exists, leaving it alone"; fi
	@pnpm install
	@cd $(API_DIR) && go mod download
	@echo "→ setup complete. Next: make dev"

##@ Development

.PHONY: dev
dev: ## Bring the whole stack up in Docker and wait for health
	@$(COMPOSE) up -d --build
	@$(MAKE) --no-print-directory wait-healthy
	@echo ""
	@echo "  $(BOLD)web$(RESET)         http://localhost:$(WEB_PORT)"
	@echo "  $(BOLD)api$(RESET)         http://localhost:$(API_PORT)/api/v1/health"
	@echo "  $(BOLD)api docs$(RESET)    http://localhost:$(API_PORT)/docs"
	@echo "  $(BOLD)grafana$(RESET)     http://localhost:3001"
	@echo "  $(BOLD)prometheus$(RESET)  http://localhost:9090"
	@echo "  $(BOLD)minio$(RESET)       http://localhost:9001"
	@echo ""

.PHONY: dev-local
dev-local: infra ## Infra in Docker, api + web natively with hot reload
	@echo "→ infra up. Run these in two terminals:"
	@echo "    make api"
	@echo "    make web"

.PHONY: infra
infra: ## Start only postgres, redis, minio (+ migrate)
	@$(COMPOSE) up -d postgres redis minio minio-init migrate
	@$(MAKE) --no-print-directory wait-healthy SERVICES="postgres redis minio"

.PHONY: api
api: ## Run the Go API natively (hot reload if `air` is installed)
	@cd $(API_DIR) && \
	if command -v air >/dev/null 2>&1; then air; \
	else echo "$(DIM)air not found — plain go run. Install: go install github.com/air-verse/air@latest$(RESET)"; \
	     go run ./cmd/api; fi

.PHONY: web
web: ## Run the Next.js dev server natively
	@cd $(WEB_DIR) && pnpm dev

.PHONY: down
down: ## Stop the stack, keep volumes
	@$(COMPOSE) down

.PHONY: clean
clean: ## Stop the stack and DESTROY all data volumes
	@printf "This deletes postgres, redis and minio data. Type 'yes' to confirm: "
	@read ans; [ "$$ans" = "yes" ] || { echo "aborted"; exit 1; }
	@$(COMPOSE) down -v --remove-orphans
	@echo "→ volumes destroyed"

.PHONY: logs
logs: ## Tail logs (SERVICE=api to narrow)
	@$(COMPOSE) logs -f --tail=100 $(SERVICE)

.PHONY: ps
ps: ## Show service status
	@$(COMPOSE) ps

.PHONY: wait-healthy
# One shell command joined with backslashes, NOT a multi-line recipe.
#
# macOS ships GNU Make 3.81 (2006), and `.ONESHELL:` — which would run a recipe's
# lines in a single shell — landed in 3.82. On 3.81 the directive is silently
# ignored and every line gets its own shell, so a `for` loop written across lines
# fails with `syntax error: unexpected end of file` and a variable set on one line
# is gone by the next. Silently, because Make does not warn about a directive it
# does not know.
#
# Backslash continuation works on every version, so that is what this uses.
wait-healthy: ## Block until services report healthy
	@services="$(or $(SERVICES),postgres redis minio api web)"; \
	echo "→ waiting for: $$services"; \
	for s in $$services; do \
	  printf "  %-12s" "$$s"; \
	  settled=""; \
	  for i in $$(seq 1 90); do \
	    cid=$$($(COMPOSE) ps -q $$s 2>/dev/null); \
	    if [ -z "$$cid" ]; then printf " not running\n"; settled="absent"; break; fi; \
	    state=$$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' $$cid 2>/dev/null); \
	    case "$$state" in \
	      healthy|running) printf " $$state\n"; settled="up"; break ;; \
	      exited|dead)     printf " $$state — check: make logs SERVICE=$$s\n"; exit 1 ;; \
	      *)               printf "."; sleep 1 ;; \
	    esac; \
	  done; \
	  if [ -z "$$settled" ]; then printf " timeout after 90s\n"; exit 1; fi; \
	done

##@ Database

.PHONY: migrate
# Runs natively, not through the compose `migrate` service.
#
# The service embeds the .sql files into its image with //go:embed, so a newly
# written migration is invisible to it until the image is rebuilt — and `migrate`
# then reports success while silently applying nothing. That is the worst possible
# failure mode for a migration tool. The container path still exists for `make dev`,
# where the image is built anyway; the developer-facing target reads from disk.
migrate: ## Apply all pending migrations (reads migrations/ from disk)
	@cd $(API_DIR) && go run ./cmd/migrate up

.PHONY: migrate-container
migrate-container: ## Apply migrations via the compose service (rebuilds the image first)
	@$(COMPOSE) build migrate
	@$(COMPOSE) run --rm migrate

.PHONY: migrate-down
migrate-down: ## Roll back the most recent migration
	@cd $(API_DIR) && go run ./cmd/migrate down

.PHONY: migrate-status
migrate-status: ## Show migration status
	@cd $(API_DIR) && go run ./cmd/migrate status

.PHONY: migrate-create
migrate-create: ## Create a migration: make migrate-create NAME=add_foo
	@test -n "$(NAME)" || { echo "NAME is required, e.g. make migrate-create NAME=add_foo"; exit 1; }
	@cd $(API_DIR) && go run ./cmd/migrate create $(NAME)

.PHONY: seed
seed: ## Seed the database with resume-derived content (idempotent)
	@cd $(API_DIR) && go run ./cmd/seed

.PHONY: seed-check
seed-check: ## Validate the seed data without touching the database
	@cd $(API_DIR) && go run ./cmd/seed -check

.PHONY: blog-sync
blog-sync: ## Index apps/web/content/blog/*.mdx into the database (idempotent)
	@cd $(API_DIR) && go run ./cmd/seed -blog-dir ../web/content/blog

.PHONY: psql
psql: ## Open psql inside the container
	@$(COMPOSE) exec postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)

.PHONY: backup
backup: ## Dump the database (runs INSIDE the container — see P8)
	@mkdir -p backups
	@out="backups/$(POSTGRES_DB)-$$(date +%Y%m%d-%H%M%S).sql.gz"
	@$(COMPOSE) exec -T postgres pg_dump -U $(POSTGRES_USER) $(POSTGRES_DB) | gzip > $$out
	@echo "→ $$out"

##@ Quality

.PHONY: test
test: test-go test-web ## Run every test suite

.PHONY: test-go
test-go: ## Go unit + integration tests (testcontainers)
	@cd $(API_DIR) && go test -race -covermode=atomic -coverprofile=coverage.out ./...

.PHONY: test-go-short
test-go-short: ## Go unit tests only, no containers
	@cd $(API_DIR) && go test -short -race ./...

.PHONY: test-web
test-web: ## Vitest unit tests (includes the contrast test)
	@cd $(WEB_DIR) && pnpm test:run

.PHONY: test-e2e
test-e2e: ## Playwright end-to-end + accessibility
	@cd $(WEB_DIR) && pnpm test:e2e

.PHONY: bundle-budget
bundle-budget: ## Check First Load JS against the gzip budget (needs a build)
	@cd $(WEB_DIR) && pnpm bundle:budget

.PHONY: lint
lint: lint-go lint-web ## Lint everything

.PHONY: lint-go
lint-go: ## golangci-lint (includes depguard layer enforcement)
	@cd $(API_DIR) && \
	if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; \
	else echo "golangci-lint not found. Install: brew install golangci-lint"; exit 1; fi

.PHONY: lint-web
lint-web: ## ESLint + tsc --noEmit
	@cd $(WEB_DIR) && pnpm lint && pnpm typecheck

.PHONY: fmt
fmt: ## Format all code
	@cd $(API_DIR) && go fmt ./... && go mod tidy
	@cd $(WEB_DIR) && pnpm format

##@ API contract

.PHONY: openapi
openapi: ## Regenerate the OpenAPI spec, then the typed TS client
	@cd $(API_DIR) && go tool swag init --v3.1 -g cmd/api/main.go -o docs --parseDependency --parseInternal
	@cd $(WEB_DIR) && pnpm openapi:generate
	@echo "→ spec: $(API_DIR)/docs/swagger.json  client: packages/api-client/src"

.PHONY: openapi-check
openapi-check: ## Fail if the committed spec is stale (CI gate)
	@$(MAKE) --no-print-directory openapi
	@git diff --exit-code -- $(API_DIR)/docs packages/api-client/src \
	  || { echo ""; echo "✗ OpenAPI spec is stale. Run 'make openapi' and commit."; exit 1; }
	@echo "→ spec is current"

##@ Production

.PHONY: prod-up
prod-up: ## Start with the production overlay
	@$(COMPOSE_ALL) up -d --build

.PHONY: prod-down
prod-down: ## Stop the production stack
	@$(COMPOSE_ALL) down

.PHONY: prod-config
prod-config: ## Render the merged production compose config
	@$(COMPOSE_ALL) config
