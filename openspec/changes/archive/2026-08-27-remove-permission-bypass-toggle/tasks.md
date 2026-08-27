## 1. permissions.rs 核心決策模型

- [x] 1.1 依設計決策「permission-bypass-mode spec 的處理方式」與「移除 Decision::Ask 而非保留但恆不觸發」：`src/permissions.rs` 的 `Context` 移除 `bypass` 欄位、`Decision` enum 移除 `Ask` 變體，`decide()` 原本兩處 `if ctx.bypass { Allow } else { Ask }` 改為固定回傳 `Allow`，`requires_human()` 整支刪除，取代原本 REMOVED Requirement `Bypass converts ASK to ALLOW without affecting DENY` 描述的行為；驗證：`cargo test` 內 `permissions` 模組測試全數通過，新增測試涵蓋唯讀專案聊天觸發 shell、聊天觸發改自己兩種情境都回傳 `Allow`，對應 Requirement `Non-MCP-tool permission decisions are always allowed except hard-coded deny cases` 的前兩個 Scenario。
- [x] 1.2 確認 4 種硬性 Deny（未註冊路徑、排程時改自己、唯讀專案寫入、唯讀專案排程跑指令）維持不變：更新既有測試斷言，確認這 4 種情境仍回傳 `Deny`；驗證：`cargo test` 內 `permissions` 模組對應測試通過，涵蓋該 Requirement 剩餘 4 個 Scenario 與 decision table。
- [x] 1.3 `src/brain.rs` 的 `GlobalGate`／`ProjectGate` 移除 `bypass_source: BypassSource` 欄位，`GlobalGate::on_permission` 對非 MCP-tool kind（`ask.kind != "other"`）一律放行、MCP-tool kind 維持只看 `allowed_titles`，取代原本 REMOVED Requirement `Bypass also gates the brain's direct file and shell actions` 描述的行為；驗證：新增或更新 `brain.rs` 測試，確認非 MCP-tool kind 一律 `true`、MCP-tool kind 仍受白名單限制，對應 Requirement `Non-MCP-tool permission decisions are always allowed except hard-coded deny cases` 的「Brain allows a non-MCP-tool-kind direct action」與「MCP tool allowlist is unaffected」兩個 Scenario。

## 2. Agent CLI 跳過權限旗標

- [x] 2.1 移除 skip_agent_permissions 參數，profile 恆帶跳過權限旗標：`src/agents/base.rs` 的 `OpenSessionOptions` 移除 `skip_agent_permissions` 欄位，`src/agents/profile.rs` 的 `AgentProfile` trait 方法簽章移除該參數，`src/agents/acp.rs` 移除傳遞該欄位的那一行，取代原本 REMOVED Requirement `Bypass spawns agent CLI with profile skip-permission flags` 描述的行為；驗證：`cargo build` 通過（編譯期會抓出所有未更新的呼叫點）。
- [x] 2.2 `src/agents/profiles/claude_code.rs`、`src/agents/profiles/cursor.rs` 移除對 `skip_agent_permissions` 的條件判斷，改為無條件附加各自的跳過權限旗標（`--permission-mode bypassPermissions`、`--force`）；`kiro.rs`、`codex.rs` 維持既有無條件旗標邏輯不變；驗證：對應 profile 測試全數通過，涵蓋 Requirement `Agent sessions always spawn with skip-permission flags` 的三個 Scenario。
- [x] 2.3 `src/brain.rs` 六處與 `src/scheduler.rs` 一處呼叫 `OpenSessionOptions` 的地方移除 `skip_agent_permissions` 欄位的建構；驗證：`cargo build` 通過，`scheduler.rs` 原本斷言 `opens[0].skip_agent_permissions` 的測試更新為不再檢查該欄位後通過。

## 3. 設定層移除 bypass_default

- [x] 3.1 `src/config.rs` 移除 `PermissionsConfig` 型別與 `Config.permissions` 欄位；`src/db/settings.rs` 的 `AppSettingsRow`、`fetch_app_settings`、`assemble()`、`write_unchecked()` 移除所有 `permissions_bypass_default`／`permissions` 相關讀寫，`LegacyYamlConfig` 移除 `permissions` 欄位；驗證：`src/db/settings.rs` 既有 `save` 後 `load` 測試更新後通過，對應 Requirement `Store assembles and validates an in-memory Config` 既有兩個 Scenario 仍成立（`Config` 型別上已無 `permissions` 欄位）。
- [x] 3.2 `src/db/schema.sql` 的 `app_settings` 表定義移除 `permissions_bypass_default` 欄位；驗證：以全新空白 DB 開 `Store::connect` 後 `PRAGMA table_info(app_settings)` 不含該欄位。
- [x] 3.3 依設計決策「app_settings.permissions_bypass_default 用一次性 DROP COLUMN 遷移」，在 `src/db/store.rs` 新增 `drop_column_if_exists(pool, table, column)` 輔助函式（比照既有 `ensure_column` 的 `PRAGMA table_info` 檢查模式），在 `apply_schema()` 對 `app_settings`／`permissions_bypass_default` 呼叫一次，實際執行 `ALTER TABLE ... DROP COLUMN ...`；驗證：新增測試對手動建出、帶有 `permissions_bypass_default` 欄位的舊版 schema 資料庫呼叫 `apply_schema`，之後 `PRAGMA table_info(app_settings)` 確認該欄位已被移除，對應 Requirement `Stale permissions_bypass_default column is dropped from existing databases` 的「Column dropped on first open after upgrade」Scenario，也涵蓋 `Store assembles and validates an in-memory Config` 新增的「Existing database with a stale permissions_bypass_default column loads successfully」Scenario。
- [x] 3.4 對已經遷移過（欄位已不存在）的資料庫重複呼叫 `apply_schema` 不噴錯誤；驗證：新增測試連續呼叫兩次 `apply_schema`，第二次仍成功，對應 Requirement `Stale permissions_bypass_default column is dropped from existing databases` 的「Repeated open on an already-migrated database is a no-op」Scenario。

## 4. 設定頁移除勾選列

- [x] 4.1 `src/settings/page.html` 移除「開機時略過權限確認」勾選列（`f-permissions.bypass_default` 相關的 HTML 與讀寫 JS）；驗證：`src/settings/tests.rs` 新增或更新測試，確認 `GET /settings/api/config` 回傳的 JSON 沒有 `permissions` 鍵、頁面不含 bypass 相關文字，對應 Requirement `Settings page has no permission-bypass control` 的兩個 Scenario。

## 5. 指令與可視化移除

- [x] 5.1 `src/commands.rs` 移除 `/bypass on|off` 指令的解析與處理，`/help`、`/start` 的說明文字移除 `/bypass` 相關描述，對應 REMOVED Requirement `User can toggle a global permission bypass via slash command`；驗證：新增或更新 `commands.rs` 測試，確認 `/bypass on` 這類文字不再被辨識為指令，改走一般聊天轉發路徑。
- [x] 5.2 `src/main.rs` 移除 process 啟動時初始化 bypass `AtomicBool`、以及原本 `bypass_default=true` 時寫警告 log 與操作群組訊息的邏輯，對應 REMOVED Requirement `Process restart resets bypass to its configured default`；驗證：`cargo build` 通過，手動確認啟動 log 不再出現任何 bypass 相關字樣。
- [x] 5.3 `src/placeholder_status.rs` 的 `initial_placeholder_text` 移除 bypass 前綴參數與邏輯，`src/brain.rs` 稽核紀錄移除「因 bypass 放行」的區分標籤，對應 REMOVED Requirement `Bypass state is visible during and after each run`；驗證：`placeholder_status` 模組測試更新後全數通過，確認狀態文字不含任何 bypass 標記。

## 6. 文件與相依 spec 措辭更新

- [x] 6.1 README.md 移除「全域 bypass」章節與 `/bypass`、`bypass_default` 相關說明，對應 REMOVED Requirement `Documentation states bypass prerequisites and risk`；驗證：檢視 README 內容確認不再出現 `/bypass` 或 `bypass_default` 字樣。
- [x] 6.2 `config.example.yaml` 移除 `permissions.bypass_default` 範例區塊；驗證：檢視檔案內容確認該區塊已移除。
- [x] 6.3 依 Requirement `Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag`、`Status edits are throttled`、`Startup hello is delivered to the operator home key` 更新對應行為與敘述：唯讀專案聊天觸發的 shell（execute）動作改為放行、狀態節流描述不再提及 bypass 前綴、啟動訊息內容列表移除 bypass 警告；驗證：`brain.rs` 專案權限測試、`placeholder_status.rs` 節流測試、啟動訊息組裝測試更新後皆通過。

## 7. 整體驗證

- [x] 7.1 執行 `cargo test`，確認全部測試通過、且原始碼中不再有對 `PermissionsConfig`、`skip_agent_permissions`、`/bypass` 指令的參照（`schedule-management` spec 裡既有的「bypass-permission arguments」措辭與 `kiro-acp-brain` spec 裡的「non-MCP bypass path」措辭維持不動，不在此範圍）；驗證：`cargo build` 與 `cargo test` 皆 0 failure。
