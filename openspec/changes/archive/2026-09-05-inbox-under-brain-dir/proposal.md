## Why

Inbox 檔（JSONL／summary／digest 狀態）目前在 `<data_dir>/inbox/`，與大腦工作目錄 `<data_dir>/.brain/` 並列；運算子希望秘書資料跟 `.brain` 放在一起，路徑更直覺。

## What Changes

- `inbox_root` 改為 `<data_dir>/.brain/inbox/`（其下仍為 `chats/`、`summaries/`、`last_digest_end.utc`）
- 單元測試與文件路徑約定同步
- 可選：若偵測到舊路徑 `<data_dir>/inbox/` 有資料且新路徑為空，啟動時搬移一次（見 design）

## Non-Goals

（見 design.md）

## Capabilities

### New Capabilities

- `inbox-layout`: 規範 inbox 檔案根目錄位於 `.brain/inbox/`

### Modified Capabilities

- `inbox-capture`: 路徑約定改為相對 `.brain/inbox/`
- `inbox-digest`: summary／狀態檔路徑相對同一根目錄

## Impact

- Affected specs: `inbox-layout`（new）、`inbox-capture`、`inbox-digest`
- Affected code:
  - Modified: `src/inbox/runtime.rs`（`inbox_root`）、相關測試；必要時 `src/main.rs` 註解／接線說明
  - Unchanged: `telegram_user.session` 仍在 data_dir 根；SQLite 設定不變
