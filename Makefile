# 不依賴 sed／grep／head，Git Bash 與 PowerShell 皆可執行。
VERSION := $(patsubst v%,%,$(shell git describe --tags --abbrev=0))
GIT_COMMIT := $(shell git rev-parse --short HEAD)
LDFLAGS := -X main.compileVersion=$(VERSION)+$(GIT_COMMIT)
# 系統匣版不帶旗標就進系統匣模式（點兩下）；主控台版不注入，維持前景模式。
TRAY_DEFAULT := -X telebrain/cmd/server.defaultTray=true

# 工具預設取 PATH；其他專案的工具版本較舊時，以 make linter GOLANGCI_LINT=<路徑> 覆寫。
GOLANGCI_LINT ?= golangci-lint
WIRE ?= wire

# Windows 資源（圖示與版本資訊）：go build 會把根目錄的 rsrc_windows_<arch>.syso 連進 exe，其他平台忽略。
GO_WINRES := github.com/tc-hib/go-winres@v0.3.3
WINRES_OUT ?= rsrc
# 沒有 .git 又沒帶 VERSION 時的版號。
WINRES_VERSION = $(or $(VERSION),0.0.0)

.PHONY: init linter linter-new icon winres build build-desktop wire test test-race contract-test contract-run

init: ## Init project
	@echo "init project..."
	go work sync

linter: ## Linter
	@echo "linter..."
	"$(GOLANGCI_LINT)" run --timeout 5m ./...
	cd pkg && "$(GOLANGCI_LINT)" run --timeout 5m ./...

# errcheck 與 nilerr 只報與 NEW_FROM 共同祖先之後新增的問題，舊的問題不報。
NEW_FROM ?= origin/main
linter-new: ## errcheck and nilerr on code added since the merge base with NEW_FROM
	@echo "linter (new code)..."
	"$(GOLANGCI_LINT)" run --timeout 5m --enable-only errcheck,nilerr --new-from-merge-base=$(NEW_FROM) ./...
	cd pkg && "$(GOLANGCI_LINT)" run --timeout 5m --enable-only errcheck,nilerr --new-from-merge-base=$(NEW_FROM) ./...

# 由 assets/icon.svg 與 assets/icon-small.svg 重新產生 assets/icon.ico 與 assets/icon-build.json；
# 需要 Playwright 與 Chromium（同 scripts/test-views.cjs，PLAYWRIGHT_MODULE 可指定套件路徑）。
icon: ## Regenerate assets/icon.ico from the SVG sources
	node scripts/make-icon.cjs

# 產生器在本機執行，不受交叉編譯的 GOOS／GOARCH 影響。
winres: export GOOS :=
winres: export GOARCH :=
winres: ## Generate the Windows resources from winres/winres.json
	go run $(GO_WINRES) make --in winres/winres.json --arch amd64,arm64 --out "$(WINRES_OUT)" --file-version=$(WINRES_VERSION) --product-version=$(WINRES_VERSION)

build: winres ## Build exec
	go build -ldflags "$(LDFLAGS)"

build-desktop: winres ## Build the Windows tray executable (no console window)
	go build -ldflags "-H windowsgui $(TRAY_DEFAULT) $(LDFLAGS)" -o telebrain-desktop.exe

wire: ## Generate wireinject
	"$(WIRE)" gen ./cmd/server

test: ## Run unit tests of the root and pkg modules
	go test ./...
	cd pkg && go test ./...

# race 偵測需要 cgo（gcc）；SQLite 在 race 下慢約二十倍，逾時放寬。
# RACE_SHARDS 是共幾組，RACE_SHARD 是第幾組（從 0 起算），預設一組全跑。測試歸在「名稱長度除以組數的餘數」那一組：
# 任何名稱都剛好屬於一組，新增的測試與 package 不必登記。
RACE_SHARDS ?= 1
RACE_SHARD ?= 0
RACE_RUN = '^(.{$(RACE_SHARDS)})*.{$(RACE_SHARD)}$$'
test-race: ## Run unit tests of the root and pkg modules with the race detector in random order (one shard with RACE_SHARD and RACE_SHARDS)
	go test -race -shuffle=on -timeout 20m -run $(RACE_RUN) ./...
	cd pkg && go test -race -shuffle=on -timeout 20m -run $(RACE_RUN) ./...

# 契約測試是獨立 module（不在 go.work 內），GOWORK=off 只能套在 contract-run；build 要用 go.work。
contract-test: build ## Build the executable, then run the contract tests against it
	$(MAKE) contract-run

contract-run: export GOWORK := off
contract-run: export TELEBRAIN_BIN := $(CURDIR)/telebrain$(shell go env GOEXE)
contract-run: ## Run the contract tests against the already built telebrain executable
	cd contract-tests && go test -count=1 -timeout 20m ./...
