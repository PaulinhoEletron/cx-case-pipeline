GOBIN := $(shell go env GOPATH)/bin
export PATH := $(PATH):$(GOBIN)

.PHONY: help fmt fmt-fix lint test test-integration build vuln dev down

help: ## Show targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "%-10s %s\n", $$1, $$2}'

fmt: ## Fail if any file is not gofmt-formatted
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "not formatted:"; echo "$$out"; exit 1; fi

fmt-fix: ## Format files in place
	gofmt -w .

lint: ## go vet + golangci-lint
	go vet ./...
	golangci-lint run ./...

test: ## Tests with race detector and coverage
	go test -race -count=1 -coverprofile=coverage.out ./...

test-integration: ## Integration tests against the compose stack
	docker compose up -d --wait
	AWS_ACCESS_KEY_ID=local AWS_SECRET_ACCESS_KEY=local go test -race -count=1 -tags=integration ./...

dev: ## Start the compose stack and run the API locally
	docker compose up -d --wait
	@envfile=.env; [ -f $$envfile ] || envfile=.env.example; \
	set -a; . ./$$envfile; set +a; go run ./cmd/api

down: ## Stop the compose stack and remove volumes
	docker compose down -v

build: ## Build all packages
	go build ./...

vuln: ## Scan dependencies and stdlib for known vulnerabilities
	govulncheck ./...
