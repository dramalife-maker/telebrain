# 不依賴 sed／grep／head，Git Bash 與 PowerShell 皆可執行。
VERSION := $(patsubst v%,%,$(shell git describe --tags --abbrev=0))
GIT_COMMIT := $(shell git rev-parse --short HEAD)
LDFLAGS := -X main.compileVersion=$(VERSION)-go+$(GIT_COMMIT)

# 工具預設取 PATH；其他專案的工具版本較舊時，以 make linter GOLANGCI_LINT=<路徑> 覆寫。
GOLANGCI_LINT ?= golangci-lint
WIRE ?= wire

.PHONY: init linter build build-desktop wire test contract-test

init: ## Init project
	@echo "init project..."
	go work sync

linter: ## Linter
	@echo "linter..."
	"$(GOLANGCI_LINT)" run --timeout 5m ./...
	cd pkg && "$(GOLANGCI_LINT)" run --timeout 5m ./...

build: ## Build exec
	go build -ldflags "$(LDFLAGS)"

build-desktop: ## Build the Windows tray executable (no console window)
	go build -ldflags "-H windowsgui $(LDFLAGS)" -o telebrain-desktop.exe

wire: ## Generate wireinject
	"$(WIRE)" gen ./cmd/server

test: ## Run unit tests of the root and pkg modules
	go test ./...
	cd pkg && go test ./...

contract-test: export GOWORK := off
contract-test: export TELEBRAIN_BIN := $(CURDIR)/telebrain$(shell go env GOEXE)
contract-test: build ## Run contract tests against the built executable
	cd contract-tests && go test -count=1 ./...
