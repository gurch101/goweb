SHELL := /usr/bin/env bash

.DEFAULT_GOAL := help

ADDR ?= :4000
DSN ?= ./tmp/goweb.db
ENV ?= development
BIN ?= ./bin/web
COVERAGE_MIN ?= 70

.PHONY: help
help: ## Show available targets.
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make <target>\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*##/ {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: run
run: ## Run the web application.
	@mkdir -p tmp
	go run ./cmd/web -addr="$(ADDR)" -dsn="$(DSN)" -env="$(ENV)"

.PHONY: tidy
tidy: ## Tidy module dependencies.
	go mod tidy

.PHONY: verify
verify: ## Verify module dependencies.
	go mod verify

.PHONY: fmt
fmt: ## Format Go code.
	go fmt ./...

.PHONY: vulncheck
vulncheck: ## Run govulncheck.
	@if command -v govulncheck >/dev/null 2>&1; then \
		govulncheck ./...; \
	else \
		go run golang.org/x/vuln/cmd/govulncheck@latest ./...; \
	fi

.PHONY: lint
lint: ## Run Go linters and architecture checks.
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	else \
		go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run; \
	fi
	@if command -v go-arch-lint >/dev/null 2>&1; then \
		go-arch-lint check; \
	else \
		go run github.com/fe3dback/go-arch-lint@latest check; \
	fi

.PHONY: coverage
coverage: ## Require each internal package with statements to meet COVERAGE_MIN percent coverage.
	@set -euo pipefail; \
	failed=0; \
	for pkg in $$(go list ./internal/...); do \
		line=$$(go test -cover "$$pkg" | tail -n 1); \
		echo "$$line"; \
		if [[ "$$line" == *"[no test files]"* || "$$line" == *"coverage: [no statements]"* ]]; then \
			continue; \
		fi; \
		coverage=$$(printf '%s\n' "$$line" | sed -n 's/.*coverage: \([0-9.]*\)%.*/\1/p'); \
		if [[ -z "$$coverage" ]]; then \
			echo "unable to determine coverage for $$pkg"; \
			failed=1; \
			continue; \
		fi; \
		awk -v coverage="$$coverage" -v min="$(COVERAGE_MIN)" -v pkg="$$pkg" 'BEGIN { if (coverage + 0 < min + 0) { printf "%s coverage %.1f%% is below %.1f%%\n", pkg, coverage, min; exit 1 } }' || failed=1; \
	done; \
	exit $$failed

.PHONY: check
check: tidy verify fmt vulncheck lint coverage ## Run all verification checks.
	go test ./...

.PHONY: docs
docs: ## Generate OpenAPI documentation.
	@if command -v swag >/dev/null 2>&1; then \
		swag init -g cmd/web/main.go -o docs; \
	else \
		go run github.com/swaggo/swag/cmd/swag init -g cmd/web/main.go -o docs; \
	fi

.PHONY: build
build: docs ## Build the web binary.
	@mkdir -p bin
	go build -o "$(BIN)" ./cmd/web

.PHONY: migration-create
migration-create: ## Create migration files. Usage: make migration-create name=create_users
	@test -n "$(name)" || (echo "name is required. Usage: make migration-create name=create_users" && exit 1)
	@ts=$$(date +%Y%m%d%H%M%S); \
	safe_name=$$(echo "$(name)" | tr '[:upper:]' '[:lower:]' | tr -cs 'a-z0-9_' '_' | sed 's/^_//;s/_$$//'); \
	touch "migrations/$${ts}_$${safe_name}.up.sql" "migrations/$${ts}_$${safe_name}.down.sql"; \
	echo "created migrations/$${ts}_$${safe_name}.up.sql"; \
	echo "created migrations/$${ts}_$${safe_name}.down.sql"
