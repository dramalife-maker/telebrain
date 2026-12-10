## Why

擁有者 2026-12-10 要把待辦 T-56 交給其他 session 查，但協調者只能從 `mytodo_list` 拿到標題與期限，讀不到內文、參數與連到的建議，只能請擁有者從控制台複製貼上。擁有者同意新增兩個唯讀工具，第一版不給原始來源訊息，只給 AI 整理過的欄位。

## What Changes

- 新 MCP 工具 `mytodo_get(todo_id)`：回傳單一待辦的完整內容（標題、狀態、類型、開始／期限／完成時間、content、params、連到的建議編號）。
- 新 MCP 工具 `inbox_advice_get(advice_id)`：回傳單一收件匣建議的 AI 整理欄位（標題、摘要、已知事實、下一步、待釐清問題、回覆草稿）、狀態、來源聊天與 thread 名稱、連到的待辦編號；不回傳原始來源訊息或輸入快照。
- 兩個工具加入常駐工具組與短暫執行的唯讀工具清單；不加入同事群組工具組。

## Non-Goals

- 原始來源訊息、輸入快照、圖片、討論串內容。
- 修改待辦或建議的能力（沿用既有工具）。
- 資料庫、設定、控制台畫面。

## Capabilities

### New Capabilities

- `coordinator-read-tools`：協調者讀單一待辦與單一收件匣建議的唯讀工具。

### Modified Capabilities

(none)

## Impact

- Affected specs: coordinator-read-tools（新）
- Affected code: services/mcp（新工具、server.go 註冊與工具清單、arguments）、沿用 application/todo/query GetTodo 與收件匣建議讀取（controllers/inbox 的 Advice 所用路徑）、cmd/server（wire）
- 測試：services/mcp 單元測試、工具清單測試、contract-tests