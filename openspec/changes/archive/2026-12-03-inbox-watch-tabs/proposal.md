## Why

擁有者回報：設定 → 收件匣的「監聽的對話」把私訊清單和群組清單上下疊在一起，要捲很久。希望像 AI Provider 那樣用分頁分開。擁有者選擇把私訊、群組直接拆進頂端分頁，只保留一層分頁。

## What Changes

- 收件匣頂端分頁由「監聽的對話／摘要與保留／帳號連線」改為「私訊／群組／摘要與保留／帳號連線」，分頁名稱帶已勾選數（例如 `私訊 7`）。
- 私訊、群組兩個分頁各自顯示同一套工具列（搜尋框、已勾選數、重新取得清單）與清單，搜尋文字兩頁共用，各頁只列出自己類型的對話（含帳號搜尋找到的）；「用 Chat ID 加入」的類型預設為目前分頁的類型。
- 「主動建議」開關移到「摘要與保留」分頁最上方，仍是勾選後立即儲存，並標示「立即生效」。
- 未連線時，私訊與群組分頁都顯示「前往帳號連線」。

## Non-Goals

- 不改勾選即存、搜尋與 Chat ID 加入的後端行為與 API。
- 不改摘要與保留、帳號連線的內容。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`: 收件匣分頁改為私訊／群組／摘要與保留／帳號連線，主動建議開關移到摘要與保留。
- `inbox-capture`: 手動與最近對話編輯白名單的描述改指私訊、群組兩個分頁。

## Impact

- 影響程式：views/index.html（收件匣分頁與面板）、views/js/settings/inbox.js（分頁切換、清單依類型分頁、已勾選數、Chat ID 預設類型）、views/js/settings/readfirst.js（各分頁生效說明，若有依分頁名稱）、views/css/pages.css（必要時）、scripts/test-views.cjs、docs/design/frontend.md 的 inbox.js 說明。
