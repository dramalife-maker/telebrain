VERSION := $(shell sed -n 's/^version = "\(.*\)"$$/\1/p' Cargo.toml | head -n 1)
GIT_COMMIT := $(shell git rev-parse --short HEAD)
LDFLAGS := -X main.compileVersion=$(VERSION)-go+$(GIT_COMMIT)

.PHONY: init linter build wire test contract-test list

init: ## Init project
	@echo "init project..."
	go work sync

linter: ## Linter
	@echo "linter..."
	golangci-lint run --timeout 5m ./...
	cd pkg && golangci-lint run --timeout 5m ./...

build: ## Build exec
	go build -ldflags "$(LDFLAGS)"

wire: ## Generate wireinject
	go generate -x -tags wireinject ./cmd/server

test: ## Run unit tests of the root and pkg modules
	go test ./...
	cd pkg && go test ./...

contract-test: build ## Run contract tests against the built executable
	cd contract-tests && GOWORK=off TELEBRAIN_BIN="$(CURDIR)/telebrain$(shell go env GOEXE)" go test -count=1 ./...

list:
	@grep '^[^#[:space:]].*:' Makefile
