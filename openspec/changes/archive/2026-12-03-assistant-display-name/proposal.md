## Why

有使用者反應不喜歡介面上的「大腦」這個詞（太擬人、意思不清楚）。擁有者決定：改為可自訂的顯示名稱，預設「助理」；只改介面與 telebrain 自己送出的訊息上的字，不告訴 AI 它的名字；設定頁左欄區塊標題先固定叫「助理」，等後續使用者回饋。

## What Changes

- 新增設定 `brain.display_name`（字串，預設「助理」，去頭尾空白後 1–20 字，空白時用預設），在設定頁「助理」區塊（原「大腦」區塊）編輯，隨設定表單儲存。擁有者已知 `app_settings` 待整理，這次多一個 key。
- 控制台所有顯示給使用者的「大腦」改用顯示名稱（標題列、設定頁、收件匣、自動化、更新紀錄以外的說明文字等）；設定頁左欄區塊標題固定為「助理」。
- telebrain 自己送到 Telegram 或回給控制台的文字（例如回覆佔位「…思考中」、啟動招呼語、錯誤與狀態訊息）裡的「大腦」改用顯示名稱。
- 送給 AI 的內容（提示、MCP 工具說明、排程草稿給 AI 的指示）不變，AI 不知道自己的顯示名稱。
- 程式內部名稱（brain 模組、API 路徑、設定 key 的 `brain.` 前綴）不變。

## Non-Goals

- 不讓 AI 以這個名字自稱。
- 不改 CHANGELOG 舊條目與規格文件裡的用詞。
- 不改 API 路徑或回應欄位名稱。

## Capabilities

### New Capabilities

- `assistant-display-name`: 助理顯示名稱的設定、預設值，以及控制台與 telebrain 自送訊息使用顯示名稱的規則。

### Modified Capabilities

（無；其他規格中寫明含「大腦」的使用者可見文字，依本能力改以顯示名稱呈現。）

## Impact

- 影響程式：domain/settings（Config 與 registry 新 key）、controllers/settings DTO 與 SaveConfig、views（index.html、js 各處使用者可見的「大腦」改由顯示名稱填入）、services/brain（佔位與狀態文字）、application/brain/query/hello.go（招呼語）、services/conversation/commands.go、controllers 中回給控制台的錯誤訊息（setup、todotype、scheduledraft 中屬使用者可見者）、scripts/test-views.cjs、Go 測試。
- 資料庫：`app_settings` 多一個 key，不改結構。
