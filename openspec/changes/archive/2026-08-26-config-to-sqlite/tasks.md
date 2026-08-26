<!--
Each task description MUST state behavior/contract + verification target.
File paths are locator context only.
-->

## 1. Schema 與 Store 讀寫

- [x] 1.1 寫失敗測試：空庫 `Store::connect` 後存在 `app_settings`／`chat_allowed`／`agents`，且 `app_settings` 無資料庫路徑欄位（Requirement「Runtime settings live in SQLite tables」；Decision: 三表 schema（純量 + allowlist + agents））。驗證：`cargo test` 該測試失敗。
- [x] 1.2 實作 schema 與空庫建表，使 1.1 通過（Decision: 三表 schema（純量 + allowlist + agents））。驗證：`cargo test` 1.1 相關測試通過。
- [x] 1.3 寫失敗測試：寫入／讀回純量、`user_ids_json`／`thread_ids_json`（含 `[null, 42]`）、`args_json` NULL vs `[]`，並組裝驗證通過的記憶體 `Config`；`admin_id` 不在任何 `user_ids` 時載入失敗（Requirements「Store assembles and validates an in-memory Config」「Agent args null means profile defaults」「config.chat.admin_id is required and must be a member of some chat's user_ids」；Decision: 單一 seam — Store 組裝 Config）。驗證：新測試失敗。
- [x] 1.4 實作 Settings 讀寫與組裝／驗證，使 1.3 通過（Decision: 單一 seam — Store 組裝 Config）。驗證：`cargo test` 相關 store／settings 測試通過。

## 2. YAML 一次性遷移

- [x] 2.1 寫失敗測試：空設定列 + 同目錄有效 `config.yaml` → 開庫後三表有資料且之後只從 SQLite 載入；無效 YAML 不寫入任何設定列；無 sibling 檔維持 first-run（Requirement「One-shot YAML import into empty settings」；Decision: YAML 一次性遷移）。驗證：新測試失敗。
- [x] 2.2 實作一次性 import（單交易），使 2.1 通過（Decision: YAML 一次性遷移）。驗證：`cargo test` 遷移相關測試通過。

## 3. 設定 API 與 UI 契約

- [x] 3.1 寫失敗測試：`GET /settings/api/config` 在有設定時 `source` 為 `store`、無／損毀時為 `template`、回傳無 `database` 欄位、secret 遮罩、PUT 成功不產生 `config.yaml.bak`、驗證失敗不寫入（Requirement「Config read and write with validation」；Decision: API `source` 使用 `store`｜`template`；移除 `database` 欄位）。驗證：新測試失敗。
- [x] 3.2 改 handlers／狀態改走 Store 讀寫，使 3.1 通過；template 仍含產生的 MCP token 與預設 `claude-code`（Requirement「First-run template includes generated MCP token」；Decision: API `source` 使用 `store`｜`template`；移除 `database` 欄位）。驗證：`cargo test` settings API 相關測試通過。
- [x] 3.3 確認 first-run 簡易表單與既有 `store` 來源走完整四分類；操作者可見字串仍不含 yaml／檔名／`__KEEP__`，且不顯示 DB 路徑（Requirements「First-run simple setup form」「Existing config keeps full settings form」「Operator-facing copy never mentions YAML」）。驗證：`cargo test` page／settings 文案與表單相關測試通過。

## 4. CLI／tray 啟動路徑

- [x] 4.1 寫失敗測試：位置參數視為 DB 路徑；tray 無參數預設 `%APPDATA%\telebrain\telebrain.db`；無載入設定時進 setup 且不退出（Requirements「Tray mode activation」「Tray-mode default config location」；Decision: CLI 位置參數改為資料庫路徑）。驗證：新測試失敗。
- [x] 4.2 改 CLI／tray／main 載入路徑與 setup 判定，使 4.1 通過；bypass 開機值來自 store 的 `permissions_bypass_default`（Requirement「Process restart resets bypass to its configured default」；Decision: CLI 位置參數改為資料庫路徑）。驗證：相關 CLI／tray／permissions 測試通過。

## 5. 文件與收尾

- [x] 5.1 更新 README（與必要的範本／CHANGELOG）：說明 DB 路徑、YAML 一次性遷移、設定改由 UI／SQLite；bypass 文件不再要求手改 YAML（Requirement「Documentation states bypass prerequisites and risk」）。驗證：人工檢查 README bypass／啟動章節符合規格情境。
- [x] 5.2 跑全量 `cargo test` 並修正因移除 YAML 執行期路徑而破碎的測試。驗證：`cargo test` 全綠。
