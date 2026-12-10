.PHONY: help run seed seed-clean verify test test-unit test-e2e test-capacity test-capacity-60s lint fmt build clean

APP_NAME := spill-api
CMD_PATH := ./cmd/main.go

help: ## Show available targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-15s %s\n", $$1, $$2}'

run: ## Run the API server
	go run $(CMD_PATH)

seed: ## Seed database with sample data
	go run ./cmd/seed/main.go

seed-clean: ## Remove all seeded/test data from DB, local uploads, and Elasticsearch
	go run ./cmd/seed/main.go -clean

test-capacity: ## Seed 1000 users, run 30s/endpoint stress sweep + 1000-user simulation, then clean up
	DURATION_SEC=30 ./tests/e2e/k6/run_capacity_sweep.sh

test-capacity-60s: ## Seed 1000 users, run 60s/endpoint stress sweep + 1000-user simulation, then clean up
	DURATION_SEC=60 ./tests/e2e/k6/run_capacity_sweep.sh

verify: ## Run verification script
	go run ./cmd/verify/main.go

test: test-unit ## Run default test suite

test-unit: ## Run unit tests (excluding e2e)
	go test $$(go list ./... | grep -v '/tests/e2e') -v

test-e2e: ## Run end-to-end tests (requires PostgreSQL via TEST_DATABASE_URL or DATABASE_URL)
	go test -tags=e2e ./tests/e2e/... -v

fmt: ## Format Go code
	gofmt -s -w .

lint: ## Run go vet static analysis
	go vet ./...

build: ## Build binary into ./bin
	mkdir -p bin
	go build -o bin/$(APP_NAME) $(CMD_PATH)

clean: ## Remove build artifacts
	rm -rf bin