## 1. Schema 與 store 層：chat_allowed rows carry an optional display label

- [x] 1.1 在 `src/db/schema.sql` 的 `chat_allowed` 表新增可選 `label TEXT` 欄位；驗證：以空白 DB 開 `Store::connect` 後 `PRAGMA table_info(chat_allowed)` 出現 `label` 欄位。
- [x] 1.2 `src/config.rs` 的 `ChatAccess` 新增 `label: Option<String>` 欄位（`#[serde(default)]`），不加入任何比對／驗證邏輯；驗證：既有 `chat-allowlist` 相關單元測試（比對邏輯）不需修改即可通過。
- [x] 1.3 `src/db/settings.rs` 的 `fetch_chat_allowed` 讀出 `label` 欄並塞進 `ChatAccess.label`，`write_unchecked` 寫入 `chat_allowed.label`（空字串／`None` 一律存成 SQL `NULL`）；驗證：新增 `settings.rs` 測試「save 帶 label 後 load 回同一個 label」與「save 不帶 label 後 load 回 `None`」，對應 Requirement `chat_allowed rows carry an optional display label` 的兩個 Scenario。

## 2. 設定頁 UI：Allowed-chat rows can be labeled in the settings UI

- [x] 2.1 `src/settings/page.html` 的 `addAllowedRow` 新增「名稱」輸入框（`data-f="label"`），以 `access.label` 帶入既有值；驗證：手動在 `/settings` 開啟允許的 Chat 列表，既有列的名稱欄位顯示原本存的 `label`。
- [x] 2.2 `collectAllowed()` 讀取該輸入框並寫入 `access.label`，輸入框空白時不寫入該欄位（等同送出時無 `label`）；驗證：`src/settings/tests.rs` 新增測試送出一列有名稱、一列名稱留白的表單，斷言儲存後的 config 前者含 `label`、後者不含，對應 `Allowed-chat rows can be labeled in the settings UI` 的兩個 Scenario。

## 3. 記憶列表附加 chat 名稱：Desktop admin can list and delete any memory（MODIFIED）／Desktop memory list shows the chat label when known

- [x] 3.1 `src/db/userdata.rs` 的 `list_all_memories` 或其呼叫端在 `src/settings/handlers.rs::list_memories` 中，依每列 `MemoryRow.chat_id`（字串）解析後查 `chat_allowed.label`，組出 `chat_label: Option<String>` 一併塞進回應 JSON；全域列與查無對應 `chat_allowed` 列或該列 `label` 為空時，`chat_label` 為 `null`；驗證：新增 `src/settings/tests.rs` 測試呼叫 `GET /api/memories`，涵蓋「命中 label」「找不到對應 chat_allowed」「全域記憶」三種情況，對應 `Desktop admin can list and delete any memory` 新增的兩個 Scenario。
- [x] 3.2 `src/settings/page.html` 的 `memoryScopeLabel(row)` 在 `row.chat_label` 非空時顯示該名稱取代裸露的 `chat_id`（例如 `工程群 / General`），`chat_label` 為空時維持原本 `chat <id> / ...` 的顯示；驗證：手動在 `/settings` 的記憶頁籤，對已標籤與未標籤的 chat 各建一筆記憶，確認前者顯示名稱、後者顯示數字 ID，對應 `Desktop memory list shows the chat label when known` 的三個 Scenario。

## 4. 文件與範例更新

- [x] 4.1 `config.example.yaml` 的 `chat.allowed.<id>` 範例區塊新增一行 `label` 欄位說明（例：`# label: 顯示用名稱（可選）`）；驗證：檢視檔案內容確認新增該行且不影響既有欄位順序與註解風格。

## 5. 整體驗證

- [x] 5.1 執行 `cargo test`，確認新增測試與既有測試全數通過；驗證：CI／本機 `cargo test` 輸出 0 failures。
