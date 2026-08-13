## Why

設定頁在設定檔缺失或讀不到時會關掉表單，叫使用者自己改 YAML。桌面 app 的使用者不懂 YAML，這條路等於設定失敗。設定介面必須是唯一的設定方式：第一次填、之後改都在同一張表單完成。

## What Changes

- 設定檔不存在或讀不到時，`GET /settings/api/config` 回傳可編的 first-run 範本（含自動產生的 MCP token），表單保持可填、可儲存
- **BREAKING**：讀取失敗不再回 `ok: false` 且不渲染表單；改為 `source: template` 加上可讀的提示，頁面仍顯示表單
- 設定頁改為左邊四個分類（聊天、大腦、Agent、系統）、右邊編輯區；中文標籤；允許的 chat 與 Agent 可新增／刪除
- 使用者可見文案不出現 YAML、`config.yaml`、`config.example.yaml`、文字編輯器、`__KEEP__`
- 儲存／套用仍作用於整份設定，放在頁腳，不隨分類分割

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`: 缺檔／讀不到改給範本表單；設定頁改為分類導覽與可增刪清單，不再把使用者趕到 YAML

## Impact

- Affected specs: `settings-web-ui`
- Affected code:
  - New: （無）
  - Modified: `src/settings/page.html`, `src/settings/handlers.rs`, `src/settings/tests.rs`, `src/config.rs`
  - Removed: （無）
