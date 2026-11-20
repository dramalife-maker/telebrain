## Problem

Go 版骨架（`go-skeleton`，go-rewrite 分支 c1877f2、f110372）已能啟動並通過 4 個目標契約測試，但五號回報資料層與設定 API 有 4 處和 Rust 版不一致：

1. 沒有預先寫入 `agent_models` 的預設模型資料。
2. 沒有把舊版 `inbox_dm_whitelist`／`inbox_group_whitelist` 搬進 `inbox_whitelist`。
3. 沒有重建舊資料庫 `todos.status` 的 CHECK 約束以允許 `doing`。
4. `PUT /settings/api/config` 缺必填欄位時不報錯。

這些差異會讓既有 Rust 版資料庫在 Go 版上行為不同，後續子系統（待辦、收件匣、agent）也會建立在不一致的基礎上。

## Root Cause

骨架只建立了資料表與欄位，未移植 Rust 版 `Store::open` 中的資料遷移與預設資料（`src/db/store.rs` 的 `seed_models`、`migrate_inbox_whitelist_from_legacy`、`ensure_todos_allow_doing`），也未移植 `Config::validate_for_save`（`src/config.rs`）的儲存前驗證。

## Proposed Solution

- 在 Go 版啟動與 `cmd/rdbms` 遷移流程中，依 Rust 版行為加入：預設模型資料寫入（已存在則不覆寫）、舊白名單搬遷後刪除舊表、`todos` CHECK 約束重建（單一交易、已允許 `doing` 則略過）。
- `PUT /settings/api/config` 依 Rust 版 `validate_for_save` 的規則逐欄驗證，回應形狀與錯誤欄位清單與 Rust 版一致。
- 以 Rust 版產生的舊格式暫存資料庫驗證遷移結果（不得使用正式 `telebrain.db`）。

## Non-Goals

- 新增任何子系統（待辦 API、MCP、收件匣等）。
- 變更 Rust 版行為。

## Success Criteria

- 空資料庫啟動後 `agent_models` 內容與 Rust 版相同；重複啟動不重複寫入、不覆寫使用者修改。
- 含舊白名單表的資料庫啟動後資料完整搬入 `inbox_whitelist`，舊表刪除。
- 舊 `todos` 約束的資料庫啟動後可寫入 `doing`，原有資料保留。
- 缺必填欄位的 `PUT /settings/api/config` 回傳與 Rust 版相同的狀態碼與欄位錯誤。
- `make test`、`make linter` 通過；4 個目標契約測試仍通過，Rust 版契約測試仍全綠。

## Impact

- Affected specs: go-runtime-skeleton
- Affected code（go-rewrite 分支）:
  - Modified: cmd/rdbms/、database/、application/settings/、controllers/settings/ 下的相關檔案
  - New: 對應的測試檔
  - Removed: none
