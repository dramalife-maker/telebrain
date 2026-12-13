## Why

擁有者實測時，外部 AI（Claude）列未完成待辦只看到 1 個，因為另外 4 個來自收件匣而被隱藏。擁有者決定：待辦是自己的事，外部 AI 應該看得到；不能給的只是收件匣本身。

## What Changes

- 移除「外部 AI 看不到收件匣來源的待辦」：`mytodo_list`、`mytodo_completed`、`mytodo_get` 對外部 client 不再過濾 `inbox_advice`、`inbox_candidate` 與連到建議的待辦，內文照原樣給（含「原始訊息」段；擁有者已知悉並決定直接給）。
- 設定頁連接 AI 第 2 步「待辦清單」的說明改為「只能看，不能改或刪；從收件匣轉來的待辦，內文也會一起給。」
- 收件匣工具仍不開放給外部 AI。
- 記憶不再限標籤：外部 AI 讀得到所有未過期的全域記憶（不含「習慣」與綁聊天的記憶）。設定頁連接 AI 第 2 步拿掉標籤 chips，只留「記憶」勾選；AI 卡片寫「看得到你的記憶」；API 不再收／回 tags 與 `available_tags`。`mcp_client_memory_tags` 資料表保留不用，留待之後資料庫整理移除（不跑 migration）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `external-mcp-gateway`: 移除需求「Inbox-derived todos are hidden from external clients」；修改「Each client sees only its whitelisted tools」「Clients are managed from the console」（記憶不限標籤）。

## Impact

- `services/mcp/external.go`（或外部待辦過濾所在處）、相關測試、`views/js/settings/external-ai.js`、`scripts/test-views.cjs`（若有斷言該文字）、`CHANGELOG.md`。
