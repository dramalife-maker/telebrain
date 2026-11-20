# 不依賴 sed／grep／head，Git Bash 與 PowerShell 皆可執行。
VERSION := $(patsubst v%,%,$(shell git describe --tags --abbrev=0))
GIT_COMMIT := $(shell git rev-parse --short HEAD)
LDFLAGS := -X main.compileVersion=$(VERSION)-go+$(GIT_COMMIT)

.PHONY: init linter build wire test contract-test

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

contract-test: export GOWORK := off
contract-test: export TELEBRAIN_BIN := $(CURDIR)/telebrain$(shell go env GOEXE)
contract-test: build ## Run contract tests against the built executable
	cd contract-tests && go test -count=1 ./...
