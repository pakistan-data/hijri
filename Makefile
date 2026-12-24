GO      ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.DEFAULT_GOAL := help
.PHONY: help build run static watch audit test race cover vet lint fmt fmt-check tidy vuln check docker clean

help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-10s %s\n", $$1, $$2}'

build: ## Build all binaries into ./bin
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/hijri-api ./cmd/server
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/ ./cmd/hijri-watch ./cmd/hijri-candidates ./cmd/hijri-static ./cmd/hijri-audit

run: ## Run the API on :8080
	$(GO) run ./cmd/server

static: ## Render the static JSON copy into ./_site
	$(GO) run ./cmd/hijri-static -out _site

watch: ## Run the watcher once (writes run.json and pr-body.md)
	$(GO) run ./cmd/hijri-watch -config feeds.yaml -out run.json -pr-body pr-body.md

audit: ## Audit the override data (embedded, or FILE=path to audit a file)
	$(GO) run ./cmd/hijri-audit $(FILE)

test: ## Run the tests
	$(GO) test ./...

race: ## Run the tests with the race detector
	$(GO) test -race -count=1 ./...

cover: ## Write coverage.out and print the total
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -n 1

vet: ## go vet
	$(GO) vet ./...

lint: ## golangci-lint (https://golangci-lint.run)
	golangci-lint run

fmt: ## Format the code
	gofmt -w .

fmt-check: ## Fail if any file needs gofmt
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run 'make fmt'"; exit 1; }

tidy: ## Tidy go.mod and go.sum
	$(GO) mod tidy

vuln: ## Scan for known vulnerabilities
	$(GO) tool govulncheck ./...

check: fmt-check vet race ## What CI runs, minus lint and vuln

docker: ## Build the container image
	docker build --build-arg VERSION=$(VERSION) -t hijri:$(VERSION) .

clean: ## Remove build output
	rm -rf bin dist _site coverage.out run.json pr-body.md
