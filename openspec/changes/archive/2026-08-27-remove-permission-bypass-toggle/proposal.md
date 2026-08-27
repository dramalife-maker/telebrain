## Why

`permission-bypass-mode` 目前是一個可切換的開關（`/bypass on|off`、`permissions.bypass_default`），但實測下來使用者幾乎不會在關閉狀態下操作：現有的三個 `PermissionGate` 實作（`DenyGate`／`GlobalGate`／`ProjectGate`）從未真的把 `Decision::Ask` 轉成一個等待使用者在 Telegram 按按鈕回覆的互動流程——`Ask` 在實作上就是 `Decision::Allow` 以外的分支，一律當場拒絕並寫一筆 audit log。也就是說，關閉 bypass 並不會換來「每個動作都問一次」的安全體驗，只會讓那整類動作（聊天觸發的 shell、改自己原始碼）完全不能用。這個開關實際上只在「這一類動作能不能用」兩個狀態間切換，不是漸進式的信任機制，維護一個從未真正用到「關閉」狀態的開關徒增程式碼與設定面的複雜度。

## What Changes

- **BREAKING**：移除 `/bypass on|off` 指令，Telegram 不再識別這個指令。
- **BREAKING**：`src/permissions.rs::decide()` 移除 `bypass` 欄位與 `Decision::Ask`；原本「`bypass` 開啟時 Ask→Allow」的兩個分支永久固定為 `Allow`。4 種既有硬性 `Deny`（未註冊路徑、排程時改自己、唯讀專案寫入、唯讀專案排程跑指令）完全不變。
- **BREAKING**：移除 `PermissionsConfig` 型別、`Config.permissions` 欄位、`app_settings.permissions_bypass_default` 資料庫欄位（含既有資料庫的 `DROP COLUMN` 遷移，不留孤兒欄位）、設定頁「開機時略過權限確認」勾選列。
- **BREAKING**：移除 `skip_agent_permissions` 這個貫穿 `OpenSessionOptions`／`AgentProfile::spawn_args`／各 profile 實作的參數；Claude Code／Cursor profile 原本被這個旗標閘控的 CLI 旗標（`--permission-mode bypassPermissions`、`--force`）永久附加，不再有條件判斷。
- 移除執行中狀態訊息與結案報告裡的 bypass 標記／區分（`placeholder_status.rs` 的 bypass 前綴、`brain.rs` 稽核紀錄裡的 bypass 標籤）。
- 移除啟動時「`bypass_default=true` 要在 log 與操作群組訊息裡警告」的邏輯（`configurable-home-thread` 的啟動訊息內容跟著簡化）。
- README／設定文件移除 bypass 相關章節。

## Capabilities

### Modified Capabilities

- `permission-bypass-mode`: 移除所有「切換旗標」相關需求（`/bypass` 指令、process 重啟還原預設值、狀態可視化、文件要求），新增一則描述「Ask 已併入 Allow，Deny 護欄不變」的永久決策模型需求。
- `settings-sqlite-store`: `app_settings` 不再有 `permissions_bypass_default` 欄位；既有資料庫在 `apply_schema` 時執行一次性 `DROP COLUMN` 遷移；`load`／`save`／`write_unchecked` 不再讀寫這個欄位。
- `settings-web-ui`: 設定頁移除「開機時略過權限確認」勾選列與對應的讀寫邏輯。
- `task-project-routing`: 「Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag」不再帶 `bypass` 參數；`write` 動作在唯讀專案上維持一律拒絕，`execute`（shell）動作在唯讀專案的聊天觸發情境下改為一律放行（取代原本「without global bypass」才拒絕的措辭）。
- `placeholder-live-status`: 「Status edits are throttled」不再提及「bypass 前綴」，因為狀態文字不再有 bypass 相關內容需要比較。
- `configurable-home-thread`: 「Startup hello is delivered to the operator home key」的訊息內容列表移除「optional bypass warning」。

## Impact

- Affected specs: `permission-bypass-mode`, `settings-sqlite-store`, `settings-web-ui`, `task-project-routing`, `placeholder-live-status`, `configurable-home-thread`
- Affected code:
  - Modified:
    - `src/permissions.rs`
    - `src/commands.rs`
    - `src/config.rs`
    - `src/db/schema.sql`
    - `src/db/store.rs`
    - `src/db/settings.rs`
    - `src/settings/page.html`
    - `src/settings/handlers.rs`
    - `src/brain.rs`
    - `src/main.rs`
    - `src/placeholder_status.rs`
    - `src/agents/base.rs`
    - `src/agents/acp.rs`
    - `src/agents/profile.rs`
    - `src/agents/profiles/claude_code.rs`
    - `src/agents/profiles/cursor.rs`
    - `src/agents/profiles/kiro.rs`
    - `src/agents/profiles/codex.rs`
    - `src/scheduler.rs`
    - `config.example.yaml`
    - `README.md`
