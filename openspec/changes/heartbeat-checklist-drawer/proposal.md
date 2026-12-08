## Why

擁有者 2026-12-08 回報：排程 › 心跳頁的「自訂項目」文字框（`#heartbeat-checklist`）直接攤在頁面上，要改成右側抽屜式編輯。

## What Changes

- 心跳頁的自訂項目改成一列摘要：`自訂項目` ＋ 項目數（`N 條`，沒有時「尚未設定」）＋鉛筆圖示的編輯按鈕（圖示優先，tooltip「編輯自訂項目」）。
- 按編輯圖示從右側滑出抽屜（沿用 Agent 頁抽屜的版面與樣式）：標題「自訂項目」、副標 `HEARTBEAT.md`、等寬字體文字框、底部「未儲存」標記與「儲存」按鈕；儲存後關閉並更新摘要。
- 有未儲存修改時關閉抽屜（✕、點陰影、Esc）先確認「放棄未儲存的修改？」。
- 儲存仍用既有 `PUT /api/heartbeat/checklist`；其他心跳設定不變。

## Non-Goals

- 改變自訂項目的格式或 API。
- 手機 Mini App。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `heartbeat`：新增「Custom checklist is edited in a side drawer」。

## Impact

- Affected specs: heartbeat
- Affected code: views/index.html（心跳區塊與抽屜）、views/js/schedule/automation.js、views/css/pages.css；可抽出 agent 抽屜共用樣式
- 測試：scripts/test-views.cjs