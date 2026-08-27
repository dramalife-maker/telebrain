## Context

`permission-bypass-mode` 目前用一個可切換旗標（`/bypass on|off`、`permissions.bypass_default`）串接三處：`src/permissions.rs::decide()` 的 `Context.bypass` 欄位（把原本會回 `Decision::Ask` 的分支改回 `Decision::Allow`）、`src/brain.rs` 的 `GlobalGate`／`ProjectGate`（大腦直接動作是否放行）、以及貫穿 `OpenSessionOptions`／各 `AgentProfile` 實作的 `skip_agent_permissions`（決定 spawn 底層 agent CLI 時要不要帶上該 CLI 自己的跳過權限旗標）。

程式碼檢視確認：現有的三個 `PermissionGate` 實作都只有 `if decision == Allow { true } else { false }` 這種二選一的邏輯，`Decision::Ask` 從未真的觸發一個等待使用者在 Telegram 按按鈕回覆的互動流程（`chat/telegram.rs::ask()` 是通用 Q&A 機制，未被任何 `on_permission` 呼叫）。因此「關閉 bypass」在今天的行為上等同「直接拒絕」，不是「問一次」。

## Goals / Non-Goals

**Goals:**

- 移除 bypass 開關本身（`/bypass` 指令、`permissions.bypass_default` 設定、對應的 UI／DB 欄位），讓原本受它閘控的動作永久放行。
- 保留 `decide()` 既有的 4 種硬性 `Deny`（未註冊路徑、排程時改自己、唯讀專案寫入、唯讀專案排程跑指令）不受影響。
- 把 `skip_agent_permissions` 這個永遠為 `true` 的參數整條移除，而不是留著一個常數 `true` 的死開關。
- 既有資料庫的 `app_settings.permissions_bypass_default` 欄位以遷移方式實際 `DROP COLUMN`，不留孤兒欄位。

**Non-Goals:**

- 不新增互動式的逐動作確認機制（例如透過 `chat/telegram.rs::ask()` 真的等使用者按按鈕）。目前的 `Ask` 從未真的這樣運作，這次改動不補這個能力，純粹是把「原本 Ask 態勢下、無 bypass 就直接拒絕」的結果改成「直接放行」。
- 不改變 4 種硬性 `Deny` 的判斷條件或優先序。
- 不變更 MCP-tool-kind（`kind == "other"`）的白名單放行邏輯——那條路徑本來就不受 bypass 影響。
- 不處理 `schedule-management` spec 裡「bypass-permission arguments」的措辭——排程觸發本來就一律套用跳過權限旗標，這次改動不影響其行為，維持原文字。

## Decisions

### 移除 Decision::Ask 而非保留但恆不觸發

`src/permissions.rs::decide()` 的 `Context` 移除 `bypass: bool` 欄位；`Decision` enum 移除 `Ask` 變體；原本 `if ctx.bypass { Allow } else { Ask }` 的兩處分支直接改成回傳 `Allow`。`requires_human()` 函式一併移除（呼叫端已確認除了 `permissions.rs` 自己的測試外沒有其他呼叫點）。

替代方案：保留 `Ask` 變體與 `bypass` 欄位、把 `bypass` 常數設成 `true`。否決理由：這會留下一個「理論上存在但實際上恆定」的分支與旗標，之後任何人讀 `decide()` 都要重新確認「這個 `Ask` 到底會不會被觸發」，違反「拿掉開關」的目的，且 `GlobalGate`／`ProjectGate` 裡 `bypass_source: BypassSource` 這個 `Arc<dyn Fn() -> bool>` 閉包也得繼續存在並到處傳遞一個恆定值。

### 移除 skip_agent_permissions 參數，profile 恆帶跳過權限旗標

`src/agents/base.rs::OpenSessionOptions.skip_agent_permissions`、`src/agents/profile.rs::AgentProfile` trait 方法簽章、以及 `claude_code.rs`／`cursor.rs`／`kiro.rs`／`codex.rs` 四個 profile 實作裡的 `skip_agent_permissions` 參數全部移除。`claude_code.rs`／`cursor.rs` 原本被這個參數閘控的旗標（`--permission-mode bypassPermissions`、`--force`）改為無條件附加，行為對齊 `kiro.rs`／`codex.rs` 本來就無條件附加自己旗標（`--trust-all-tools`、`--yolo`）的寫法。`src/brain.rs` 六處呼叫點與 `src/scheduler.rs` 一處呼叫點都移除這個欄位的建構；`src/agents/acp.rs` 傳遞這個欄位給 profile 的那行一併移除。

替代方案：保留欄位、所有呼叫點固定傳 `true`。否決理由：這條參數當初存在的唯一理由就是「bypass 開啟或排程觸發時才加旗標」，拿掉 bypass 之後它在所有呼叫點都變成 `true`，是一個永遠不會是 `false` 的參數，不如直接刪除。

### app_settings.permissions_bypass_default 用一次性 DROP COLUMN 遷移

`src/db/schema.sql` 的 `app_settings` 表定義直接拿掉這個欄位；`src/db/store.rs::apply_schema()` 新增一個 `drop_column_if_exists(pool, "app_settings", "permissions_bypass_default").await?` 呼叫，用跟既有 `ensure_column()` 相同的模式（先 `PRAGMA table_info` 檢查欄位是否存在，存在才執行 `ALTER TABLE ... DROP COLUMN ...`），確保重複執行是安全的（欄位已經不存在時直接跳過）。SQLite 的 `DROP COLUMN` 需要 3.35.0（2021-03）以上，專案透過 sqlx bundled 的 SQLite 版本較新，足以支援。

替代方案：不處理既有欄位，讓它變成孤兒欄位。否決理由：使用者明確要求不留孤兒欄位。

### permission-bypass-mode spec 的處理方式

這次改動用 `MODIFIED`／`REMOVED`／`ADDED` 需求操作同一個 `permission-bypass-mode` capability 目錄，而不是新增一個改名後的 capability。原本描述切換旗標行為的需求（`/bypass` 指令、process 重啟還原預設值、狀態可視化、文件要求、brain 直接動作、agent CLI 旗標）整批用 `REMOVED` 處理；核心「Ask 併入 Allow、Deny 護欄不變」的決策模型改寫成一則新的 `ADDED` 需求。

替代方案：把核心決策模型搬到一個新 capability（例如 `permission-decision`），讓 `permission-bypass-mode` 整個消失。否決理由：Spectra 的 delta 模型沒有「重新命名 capability 目錄」的原生操作；用 `REMOVED` 清空再 `ADDED` 新內容雖然目錄名稱會暫時跟內容不完全對應，但這是工具限制下最小風險的做法，之後如果要順手改名可以是另一個獨立的文件性變更。

## Implementation Contract

**行為**：
- 任何原本因為 `bypass=false` 而被 `decide()` 判 `Ask` 的情境（唯讀專案聊天觸發 shell、聊天觸發改自己原始碼）現在一律回傳 `Allow`。4 種硬性 `Deny` 情境（`in_scope=false`；`is_self=true` 且 `trigger=Schedule`；`writable=false` 且 `action=Write`；`writable=false` 且 `action=Shell` 且 `trigger=Schedule`）行為完全不變。
- 使用者對 telebrain 發送 `/bypass on`、`/bypass off` 或單獨的 `/bypass` 時，這段文字不再被辨識為指令，走一般聊天訊息轉發給大腦的路徑（跟其他未知指令前綴一致的行為）。
- 每一次開啟或恢復 ACP agent session（不論聊天觸發或排程觸發），claude-code／cursor profile spawn 出的 argv 都固定包含各自的跳過權限旗標；kiro／codex 的 argv 不受影響（它們本來就無條件帶自己的旗標）。
- 設定頁不再顯示「開機時略過權限確認」勾選列；`GET /settings/api/config` 回傳的 JSON 不再有 `permissions` 欄位。
- 執行中狀態訊息與結案報告不再出現任何 bypass 相關前綴或標籤。
- 啟動時傳送的操作群組訊息不再包含 bypass 警告文字。

**介面／資料形狀**：
- `src/permissions.rs`：`Context` 移除 `bypass: bool` 欄位；`Decision` enum 只剩 `Allow`／`Deny` 兩個變體；`decide(ctx: Context) -> Decision` 簽章不變（少一個成員）；`requires_human` 函式整支移除。
- `src/config.rs`：移除 `PermissionsConfig` 型別與 `Config.permissions` 欄位。
- `src/db/schema.sql`：`app_settings` 定義移除 `permissions_bypass_default` 欄位。
- `src/db/store.rs`：新增 `async fn drop_column_if_exists(pool: &SqlitePool, table: &str, column: &str) -> sqlx::Result<()>`，在 `apply_schema()` 內對 `app_settings`／`permissions_bypass_default` 呼叫一次。
- `src/agents/base.rs`：`OpenSessionOptions` 移除 `skip_agent_permissions: bool` 欄位。
- `src/agents/profile.rs` 與四個 `src/agents/profiles/*.rs`：`AgentProfile` trait 的 `spawn_args`（或對應方法）簽章移除 `skip_agent_permissions` 參數；`claude_code.rs`／`cursor.rs` 內原本的條件判斷改為無條件執行。

**失敗模式**：
- 舊版 `config.yaml`（一次性匯入路徑 `import_yaml_if_empty`）若仍帶 `permissions:` 區塊，因為 `LegacyYamlConfig` 用 `#[serde(deny_unknown_fields)]` 且該欄位已從型別移除，解析會失敗，`import_yaml_if_empty` 依既有行為回傳 `ImportOutcome::Failed`（不寫入任何列，也不阻擋開庫）——這是既有錯誤路徑的自然延伸，不需要新增特殊處理。
- 對已存在且欄位已經被前一次啟動移除過的資料庫，`drop_column_if_exists` 檢查到欄位不存在時直接跳過，不噴錯誤。

**驗收標準**：
- `cargo test` 全數通過，包含 `src/permissions.rs` 更新後的測試（原本斷言 `Ask` 的測試改斷言 `Allow`，4 個 `Deny` 測試不變）。
- 新增一個 `store.rs` 測試：對一個帶有舊版 `permissions_bypass_default` 欄位的既有資料庫檔案呼叫 `apply_schema`，之後 `PRAGMA table_info(app_settings)` 確認該欄位已經不存在。
- 手動或整合測試確認 `/bypass on` 之類的文字被當一般聊天訊息處理，而不是指令錯誤或指令用法提示。
- 手動確認設定頁 `/settings` 已無「開機時略過權限確認」勾選列，且儲存設定後 `GET /settings/api/config` 回傳的 JSON 沒有 `permissions` 鍵。

**範圍邊界**：
- 範圍內：本文件列出的所有檔案與上述行為變更。
- 範圍外：新增任何形式的互動式逐動作確認 UI；改變 4 種硬性 `Deny` 的判斷條件；`schedule-management` spec 裡「bypass-permission arguments」的措辭；`kiro-acp-brain` spec 裡「non-MCP bypass path」的措辭（該路徑行為本來就不區分 bypass 開關狀態的敘述方式，維持原文字）。

## Risks / Trade-offs

- [風險] 移除 `/bypass` 指令與 `permissions.bypass_default` 是不可逆的程式碼層變更，之後若需要恢復「唯讀模式」得靠 redeploy 舊版本，沒有執行期開關。→ 緩解：使用者已明確確認接受這個取捨（沒有任何情境不需要 bypass）；4 種硬性 `Deny` 護欄完全保留，未註冊路徑與唯讀專案寫入依然被擋。
- [風險] `ALTER TABLE ... DROP COLUMN` 需要較新版本的 SQLite，若執行環境的 SQLite 版本過舊會在啟動時失敗。→ 緩解：專案透過 sqlx 使用 bundled SQLite（非系統 libsqlite3），版本足夠新；`cargo test` 的遷移測試會在 CI 環境提前發現版本問題。
- [風險] 一般聊天觸發的 session 現在也會永遠帶上底層 agent CLI 的跳過權限旗標，連 CLI 自己內建的確認機制也一併跳過，攻擊面比「只有排程觸發才跳過」更大。→ 緩解：這正是使用者要的效果（不想在正常聊天情境下被 CLI 自己的權限提示卡住），且 telebrain 這層的 4 種硬性 `Deny` 仍然先擋在 agent CLI 之前生效。
