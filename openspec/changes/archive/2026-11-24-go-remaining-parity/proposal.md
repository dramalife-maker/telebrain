## Why

Go 版已經通過第一到十一批全部契約測試。比對 Rust 與 Go 的 MCP 工具和 HTTP 路由，只剩排程範本沒搬，而使用者已經決定不做。不過還有幾項 Rust 行為依賴真實 MTProto 或桌面環境，契約測試涵蓋不到，需要在 Go 補齊或確認：

- 過大文件改走 MTProto 下載（`mtproto-document-fallback`）。
- 主動建議來源標籤的 topic 名稱查詢（`inbox-proactive-advice`「Bounded topic lookup through the existing user connection」）。
- 啟動時 `group_id` 預檢（`group-id-preflight`）。
- 系統匣的「用瀏覽器開啟」（`browser-launch`）。

## What Changes

- 過大文件改走 MTProto：Bot API 下載回報檔案過大、且有已連線的使用者帳號時，經 MTProto 抓同一則訊息並寫到原本選定的路徑；行為比照 Rust 版與 `openspec/specs/mtproto-document-fallback`。
- topic 名稱查詢：建議來源標籤缺 topic 名稱時，經既有的使用者帳號連線有上限地查詢；行為比照 Rust 版。
- `group_id` 預檢：比照 `group-id-preflight` 兩條 Requirement。先確認 Go 是否已實作，缺的部分補上。
- 系統匣「用瀏覽器開啟」：比照 `browser-launch`，在 `go-desktop-shell` 的選單加上這個項目。先確認 Go 是否已實作，缺的部分補上。

## Non-Goals

- 排程範本（使用者決定不做）。
- 安裝程式、WebView2、版本號來源（另開規格）。

## Capabilities

### New Capabilities

- `go-remaining-parity`：Go 版補齊依賴真實 MTProto 或桌面環境、契約測試無法涵蓋的 Rust 行為。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-remaining-parity（新）
- Affected code（go-rewrite 分支）:
  - Modified: services/telegram（附件下載的過大退回）、services/userclient（文件抓取、topic 名稱查詢）、services/inbox（建議來源標籤）、cmd/server（啟動預檢）、services/desktop（系統匣選單）與測試
  - Removed: none
