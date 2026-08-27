## 1. Config 遮罩與產生邏輯（src/config.rs）

- [x] 1.1 `Config::masked()` 無條件把 `mcp.token` 換成 `SECRET_MASK`（不論原值是否為空），落實「遮罩範圍擴大到 mcp.token，且不論原值是否為空一律遮罩」的設計決策。驗證：`src/config.rs` 新增／更新單元測試，分別對非空與空的 `mcp.token` 輸入呼叫 `masked()`，斷言輸出的 `mcp.token` 皆為 `SECRET_MASK`。
- [x] 1.2 `Config::keep_masked_secrets()` 在 `self.mcp.token == SECRET_MASK` 時，無條件從 `original.mcp.token` 還原（不像 `chat.token` 只在遮罩值時才還原，這裡是同一條件但涵蓋任何原值狀態）。驗證：`src/config.rs` 單元測試，帶入任意 `original.mcp.token` 與 `self.mcp.token = SECRET_MASK`，斷言呼叫後 `self.mcp.token` 等於 `original.mcp.token`。
- [x] 1.3 `Config::first_run_template()` 的 `mcp.token` 改為固定空字串，不再呼叫 `uuid::Uuid::new_v4()`，落實「mcp.token 產生邏輯收斂到儲存流程，`first_run_template()` 不再產生亂數」的設計決策。驗證：更新 `src/config.rs` 既有測試 `first_run_template_產出空token與產生的mcp_token`（移除對亂數產生、非空、無 hyphen 的斷言，改為斷言 `mcp.token` 為空字串）。

## 2. Settings API 行為（src/settings/handlers.rs）

- [x] 2.1 `get_config` 的 `store`、`template`、`invalid` 三個分支皆呼叫 `.masked()` 後才序列化回應（落實設計決策「GET /settings/api/config 的三種回應路徑統一呼叫 masked()」），使 `GET /settings/api/config` 在任何 `source` 下 `config.mcp.token` 都等於 `SECRET_MASK`，滿足規格「Config read and write with validation」需求中的「MCP token masked on every response」情境。驗證：`src/settings/tests.rs` 新增整合測試，分別對 DB 為空、DB 有效、DB 資料無法組成有效設定三種情境呼叫 `GET /settings/api/config`，斷言回應的 `config.mcp.token` 皆為 `SECRET_MASK`。
- [x] 2.2 `put_config` 在沒有既有設定列（`LoadOutcome::Empty`／`LoadOutcome::Invalid`／DB 讀取錯誤）且請求的 `mcp.token` 等於 `SECRET_MASK` 時，於驗證與寫入前產生一組新的 `uuid::Uuid::new_v4().simple().to_string()` 寫入 `config.mcp.token`，滿足「MCP token generated on first save」情境，存檔不得因缺少 `mcp.token` 而回傳驗證錯誤。驗證：`src/settings/tests.rs` 新增測試，對空 DB 送出 `mcp.token: "__KEEP__"` 的 PUT，斷言回應 `ok: true`，且寫入 DB 的 `mcp.token` 為非空、不含 `-` 的字串。
- [x] 2.3 `put_config` 在有既有設定列時，不論請求送來的 `mcp.token` 為何值，寫入 DB 的 `mcp.token` 一律沿用既有設定原值，滿足「MCP token preserved on save regardless of submitted value」情境。驗證：`src/settings/tests.rs` 新增測試，先建立一筆設定，再用任意（含明文亂填）`mcp.token` 值送出 PUT，斷言存檔後 DB 中的 `mcp.token` 與存檔前相同。

## 3. Settings 頁面（src/settings/page.html）

- [x] 3.1 移除 `mcp.token` 的可視 `<label>` 與文字 `<input>`，改用使用者無法看到、無法編輯的隱藏欄位（`type="hidden"`）承接 GET 回應給的遮罩值並在組裝 PUT payload 時原樣讀出送回，落實「前端用隱藏欄位承接遮罩值，不做成可見輸入框」的設計決策。驗證：手動開啟 Settings 頁面，確認畫面上找不到任何 MCP token 的標籤或輸入框；開啟瀏覽器開發工具檢查 PUT 請求 body 仍含 `mcp.token: "__KEEP__"`，且存檔回應為 `ok: true`。
- [x] 3.2 首次啟動（DB 尚無設定列）情境下完整跑過 Settings 頁面填寫並存檔一次，確認存檔成功後 MCP server 仍可正常回應本機 agent CLI 帶著 `Authorization: Bearer` 的請求（`src/mcp/server.rs` 的 token 驗證不失敗）。驗證：手動啟動桌面版，走過「首次設定 → 存檔 → 讓 agent 送出一次訊息」流程，確認沒有因 MCP token 驗證失敗而報錯。
