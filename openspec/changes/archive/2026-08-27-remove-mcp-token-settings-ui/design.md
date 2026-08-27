## Context

`mcp.token` 是 telebrain process 本機起的 MCP server（`axum` router，`src/mcp/server.rs::build_router`）與其 spawn 出的 agent CLI（`src/agents/acp.rs`，帶 `Authorization: Bearer <token>`）之間的 localhost-only 認證秘密。它不是使用者要手動配置到外部工具的憑證，性質上等同一組系統內部產生的隨機金鑰。

目前實作把它當成一般可編輯欄位處理：
- `src/config.rs` 的 `Config::masked()` 只遮罩 `chat.token`；`GET /settings/api/config` 的 `store`、`template`、`invalid` 三種回應路徑都以明文回傳 `mcp.token`。
- `src/settings/page.html` 用一個標準文字輸入框顯示、且允許使用者直接編輯 `mcp.token`。
- `Config::first_run_template()`（`src/config.rs`）每次呼叫都用 `uuid::Uuid::new_v4()` 產生一組新 token，但這組值目前只在「使用者從未改動輸入框」的巧合下才會被存進 DB；沒有一個明確、單一的「這是 mcp.token 真正產生的地方」。

既有 `chat.token` 已經有一套「遮罩值往返」機制可以複用：`masked()` 把明文換成 `SECRET_MASK`（`"__KEEP__"`）回給前端；`keep_masked_secrets()` 在 PUT 收到 `SECRET_MASK` 時，從既有設定還原原值。這次要把同一套機制套用到 `mcp.token`，並移除它在 UI 上的可視可編輯狀態。

## Goals / Non-Goals

**Goals:**

- `mcp.token` 不再以明文出現在任何 `GET /settings/api/config` 回應（`store`／`template`／`invalid` 三種情況都要遮罩）。
- 使用者在 Settings 頁面看不到、也無法編輯 `mcp.token`。
- 首次建立設定（DB 尚無 `app_settings` 列）時，儲存流程能在沒有使用者輸入的情況下自動產生一組有效 `mcp.token`，不可因「token 為空」而擋掉存檔。
- `mcp.token` 的產生邏輯只有一個入口點。

**Non-Goals:**

- 不新增「重新產生 MCP token」的操作（使用者不需要主動輪替這組內部金鑰；若未來要支援輪替，屬於另一個獨立需求）。
- 不改變 `mcp.token` 的格式（維持 hyphen-less uuid）、不改變它在 `src/mcp/server.rs` / `src/agents/acp.rs` 的既有驗證與帶入方式。
- 不移動 `token` 欄位出 `McpConfig` 結構、不放寬 `#[serde(deny_unknown_fields)]`；PUT payload 仍需帶一個 `mcp.token` 欄位（值固定是遮罩值），維持與 `chat.token` 一致的往返協定，避免為此單獨改寬 JSON schema。
- 不處理 `mcp.host` / `mcp.port`（它們不是 secret，維持現況可見可編輯）。

## Decisions

### 遮罩範圍擴大到 mcp.token，且不論原值是否為空一律遮罩

`chat.token` 的 `masked()` 邏輯是「非空才遮罩」（空字串代表尚未設定，直接顯示空字串讓前端判斷要不要顯示提示）。`mcp.token` 不採用相同的「空值不遮」規則，而是無條件遮罩成 `SECRET_MASK`——因為前端完全不需要知道它「是否已設定」，也不需要對使用者顯示任何相關提示文字。

替代方案：比照 `chat.token` 只在非空時遮罩。捨棄原因：`mcp.token` 在正常運作下永遠非空，「非空才遮罩」規則等同「一律遮罩」，沒有理由保留判斷分支；但如果保留該分支，日後 `mcp.token` 若因故是空字串（例如舊資料或誤植），會意外以明文（空字串本身雖不敏感，但這個分支邏輯本身容易被誤用複製到其他 secret 上）洩漏遮罩機制的細節。無條件遮罩更單純、更不容易被誤用。

### GET /settings/api/config 的三種回應路徑統一呼叫 masked()

`src/settings/handlers.rs::get_config` 目前只有 `LoadOutcome::Loaded` 分支呼叫 `.masked()`；`template`／`invalid` 分支直接序列化 `Config::first_run_template()`，未經遮罩。改為三個分支都呼叫 `.masked()`。因為 `masked()` 對 `chat.token` 的「空字串不遮」規則在 template 情境下本來就是 no-op（template 的 `chat.token` 本來就是空字串），這個改動對既有行為無副作用，只讓 `mcp.token` 這個新遮罩規則同時套用到三條路徑。

### mcp.token 產生邏輯收斂到儲存流程，`first_run_template()` 不再產生亂數

`first_run_template()` 目前產生的 `mcp.token` 值，因為新規則下 GET 回應永遠遮罩它，前端永遠看不到、也永遠不會把它原樣送回來——這組亂數事實上從未被實際採用過。改為 `first_run_template()` 的 `mcp.token` 固定為空字串，產生邏輯集中到 `src/settings/handlers.rs::put_config`：當「沒有既有設定列」（`LoadOutcome::Empty` 或 `LoadOutcome::Invalid` 或 DB 讀取錯誤）且送來的 `mcp.token` 等於 `SECRET_MASK`（沒有原值可還原）時，寫入前產生一組新的 `uuid::Uuid::new_v4().simple().to_string()`。

替代方案：保留 `first_run_template()` 產生亂數，並讓前端把它原樣存進一個 hidden input、於首次存檔時送回。捨棄原因：這需要前端在「首次」與「更新」兩種情境下走不同的欄位來源（template 給的真值 vs. 一般情況的遮罩值），邏輯分岔且容易在忘記同步 template 產生規則時產生不一致；集中到後端單一產生點，前端永遠只認得「遮罩值」一種狀態，不需要區分首次或非首次。

### 前端用隱藏欄位承接遮罩值，不做成可見輸入框

`src/settings/page.html` 移除 `mcp.token` 的 `<label>` 與可見 `<input>`，改用一個不在畫面上顯示、使用者無法互動的欄位（例如 `type="hidden"`）承接 GET 回應給的遮罩值，並在組裝 PUT payload 時原樣讀出送回。沿用既有的 `setVal`/`val` 輔助函式與 `f-mcp.token` 這個既有 id，只改變它的呈現方式（拿掉 label、input 改為 hidden、拿掉外層可見的表單列），不改變資料流的程式碼路徑。

替代方案：前端完全不送 `mcp.token` 欄位，後端把 `McpConfig.token` 標成 `#[serde(default)]`。捨棄原因：這會讓 `mcp.token` 在 PUT payload 中的存在與否產生兩種語意（「沒帶」vs「帶了遮罩值」），且需要放寬 `deny_unknown_fields` 相關的欄位必要性，改動面比隱藏欄位大；隱藏欄位方案不改 `McpConfig` 的 serde 屬性，改動範圍最小。

## Implementation Contract

**行為**：
- `GET /settings/api/config` 在 `source` 為 `store`、`template`、`invalid` 任一情況下，回應中 `config.mcp.token` 一律等於 `SECRET_MASK`（`"__KEEP__"`），不再出現明文或 first-run 亂數值。
- `PUT /settings/api/config`：
  - 有既有設定列（`LoadOutcome::Loaded`）時，不論送來的 `mcp.token` 是什麼，寫入 DB 的值一律沿用既有設定的 `mcp.token`（比照現有 `chat.token` 收到 `SECRET_MASK` 時的還原行為，但 `mcp.token` 是無條件還原，不判斷是否等於 `SECRET_MASK`）。
  - 沒有既有設定列（`LoadOutcome::Empty`／`LoadOutcome::Invalid`／DB 讀取錯誤）時，若送來的 `mcp.token` 等於 `SECRET_MASK`，伺服器在驗證與寫入前自動產生一組新的 hyphen-less uuid 作為 `mcp.token`。存檔不得因「使用者沒填 mcp.token」而回傳驗證錯誤。
- Settings 頁面（`src/settings/page.html`）不再出現任何 `mcp.token` 的可視標籤或輸入框；使用者無法在畫面上看到或修改這個值。

**驗證方式**：
- `src/settings/tests.rs` 新增／修改測試：`GET /settings/api/config` 在 `store`、`template`、`invalid` 三種情境下 `config.mcp.token` 皆為 `SECRET_MASK`。
- `src/settings/tests.rs`：首次 PUT（DB 無既有列，payload 的 `mcp.token` 為 `SECRET_MASK`）成功寫入，且寫入後的 `mcp.token` 為非空、不含 `-` 的字串；不因缺少明確 `mcp.token` 值而回傳 400。
- `src/settings/tests.rs`：已有既有列時，PUT 送任意 `mcp.token`（含明文亂填的值）都不影響 DB 中原本的 `mcp.token`。
- `src/config.rs` 單元測試：`masked()` 對非空與空的 `mcp.token` 都回傳 `SECRET_MASK`；`keep_masked_secrets()` 在 `self.mcp.token == SECRET_MASK` 且有 `original` 時還原原值。
- 手動驗證：啟動桌面版、開啟 Settings 頁面，確認畫面上沒有任何 MCP token 欄位可見；首次存檔後 MCP server 仍可被本機 agent CLI 正常呼叫（`src/mcp/server.rs` 驗證 token 不失敗）。

**範圍邊界**：
- 涵蓋：`src/config.rs`（`masked()`、`keep_masked_secrets()`、`first_run_template()`）、`src/settings/handlers.rs`（`get_config`、`put_config`）、`src/settings/page.html`（移除可視欄位）、`src/settings/tests.rs`（對應測試調整）。
- 不涵蓋：`src/mcp/server.rs` 對 token 的驗證邏輯、`src/agents/acp.rs` 帶入 `Authorization` header 的方式——這兩處消費 `config.mcp.token` 的內部程式碼路徑不變。
- 不涵蓋：新增 regenerate 操作、改變 `mcp.host`／`mcp.port` 的呈現方式。

## Risks / Trade-offs

- [風險] 首次存檔時若「沒有既有列」判斷邏輯與「自動產生 token」邏輯散落在 `put_config` 多個分支，未來新增分支時可能漏掉自動產生 → 緩解：`put_config` 現有 match 已經對「有原值」與「無原值」分兩大類分支處理 `chat.token`，把 `mcp.token` 的自動產生邏輯放進同一組分支即可，不需要新增額外的判斷路徑；並用單元測試覆蓋所有分支組合。
- [風險] 隱藏欄位仍會出現在 DOM 中，若日後有人在瀏覽器開發工具檢視原始碼，理論上還是能找到那個 `<input type="hidden">` 存在——但因為值本身已經是遮罩值（`SECRET_MASK`），不是明文 token，不構成資訊外洩 → 不需額外緩解。

## Migration Plan

不涉及資料庫 schema 或既有資料遷移；純粹是 API 回應內容與前端呈現方式的行為變更，隨版本部署即生效，無需資料轉換步驟。既有 DB 中已存在的 `mcp.token` 值不受影響、原樣沿用。
