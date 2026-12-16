## Why

轉寄進來的訊息只在第一行標 `[FYR | 來自 …]`，原文本身沒有包成不可信資料，寄件人名稱也沒淨化。別人寫的內容（含名稱裡的換行與角括號）可以偽裝成系統文字，讓大腦當成指示。

外部 MCP 入口遇到帶 `Origin` 的請求只記一行警告，照常服務。瀏覽器裡的網頁發請求才會帶 `Origin`；AI 服務從自己的伺服器連進來不會帶。入口經 Funnel 對外，網頁不該能呼叫它。

## What Changes

- 轉寄的原文放進 `UNTRUSTED_FORWARDED_MESSAGE` 區塊，逐行處理：保留換行，角括號換成 `‹ ›`（和同事群組的做法相同，`a<b`、`->` 意思不變），內文關不掉區塊。
- `[FYR | 來自 …]` 的來源名稱淨化，換行與角括號不能偽造下一行，方括號換成全形，不能提早結束那一行。
- 大腦的開場說明補一句：轉寄原文在 `UNTRUSTED_FORWARDED_MESSAGE` 區塊裡。
- 外部 MCP 入口：Host 通過後，帶 `Origin` 的請求一律回 403（在檢查 token 之前），計入拒絕紀錄的上限；不再有「只記 log」的行為。

## Non-Goals

- 不改主控台與內部 `/mcp` 的 Origin 檢查。
- 不加 Origin 白名單。
- 不改轉寄以外的訊息格式。

## Impact

- Affected specs: forward-fyr-label、external-mcp-gateway（各 MODIFIED 一條）
- Affected code: `domain/untrusted`（`SanitizeLines`、`LinesBlock`）、`services/telegram/dispatcher.go`（`applyForwardPrefix`）、`domain/settings/default_briefing.txt`、`services/mcpgateway/gateway.go`
- 從瀏覽器直接連外部入口的 AI 工具會連不上；合併前可在資料目錄的 `logs` 搜 `external mcp request carries an Origin header` 確認沒有這類連線。
