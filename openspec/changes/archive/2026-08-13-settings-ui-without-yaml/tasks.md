## 1. First-run template API

- [x] 1.1 寫失敗測試：`Config::first_run_template` 產出空 `chat.token`、空 `allowed`、`mcp.port` 8765、非空 `mcp.token`、`brain.agent` 與 enabled `claude-code` agent（對應設計「first_run_template 用程式組預設、MCP token 用 uuid」與需求 First-run template includes generated MCP token）。驗證：`cargo test first_run_template` 失敗，因為該函式尚不存在
- [x] 1.2 寫失敗測試：設定檔不存在時 `GET /settings/api/config` 回 `ok: true`、`source: "template"`、`notice` 非空且不含 yaml／檔名／文字編輯器；損壞 YAML 同樣回 template（對應設計「GET 缺檔與讀不到時回傳範本」、需求 Config read and write with validation、Operator-facing copy never mentions YAML）。驗證：`cargo test get_config` 中新測試失敗；並把既有 `get_config_設定檔損壞時回傳錯誤摘要` 改成新契約後同樣紅燈
- [x] 1.3 實作 `Config::first_run_template` 與 `get_config` 新契約，使 1.1／1.2 通過。驗證：`cargo test first_run_template get_config` 通過

## 2. 缺檔寫入

- [x] 2.1 寫測試並實作（若 `Config::save` 已跳過不存在的備份則只補測試）：缺檔路徑上 PUT 一份通過驗證的設定（token、admin、group、allowed 齊）會建立檔案且不產生 `.bak`。驗證：`cargo test put_config` 含「First save creates the file without backup」行為的測試通過

## 3. 設定頁分類與清單

- [x] 3.1 寫失敗測試：`PAGE_HTML` 含左邊四分類「聊天」「大腦」「Agent」「系統」，且不含 `yaml`／`YAML`／`config.yaml`／`config.example.yaml`／`文字編輯器`／`__KEEP__`（對應設計「左邊四分類導覽、儲存套用仍整份」「文案不提 YAML」與需求 Settings page left navigation、Operator-facing copy never mentions YAML）。驗證：`cargo test page_html` 失敗
- [x] 3.2 改寫設定頁為左 nav 右內容，預設顯示聊天，儲存／套用仍送整份 config；`source === "template"` 時顯示 `notice`、不 disable 儲存、不顯示設定檔路徑；已有 token 顯示「已設定」而非遮罩字串當說明。驗證：3.1 測試通過；`load()` 不再在缺檔時清空表單
- [x] 3.3 聊天 allowlist 與 Agent 目錄改為可新增／刪除的列；空 allowlist 仍顯示一列空白列；收集時略過 chat id 與 user ids 都空的列（對應設計「中文標籤與可增刪清單」與需求 Allowlist and agent rows can be added and removed）。驗證：`PAGE_HTML` 測試斷言含新增列控制；手動在設定頁新增一列 chat 後儲存，寫出的設定含該 chat id
- [x] 3.4 PUT 回逐欄位錯誤時切到含該欄位的分類並標紅。驗證：儲存一個缺 token 的範本，頁面停在聊天分類且 token 列顯示錯誤

## 4. Setup mode 與迴歸

- [x] 4.1 確認 Setup mode on invalid config or port conflict 既有路徑仍進設定模式（缺檔／損壞／port 衝突不殺 process），只是設定頁改為可編表單。驗證：`cargo test` 中既有 setup／supervise 相關測試通過，且 1.x–3.x 新測試全綠

