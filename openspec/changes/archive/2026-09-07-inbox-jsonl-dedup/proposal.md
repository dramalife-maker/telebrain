## Why

Inbox JSONL 在 MTProto `catch_up`／gap 重送時會對同一 `(thread_id, message_id)` 重複 append，digest 與人工檢視會看到重複列。需要在寫入路徑做冪等去重，且不能每次寫入都線性掃全檔。

## What Changes

- `append_record`（或同等寫入入口）對同一 chat 內已存在的 `(thread_id, message_id)` **跳過寫入**，回傳可區分「新寫／已存在略過」
- 以 per-chat 記憶體 `HashSet` 做熱路徑查詢；該 chat 首次寫入前懶載入既有 JSONL 建索引
- 單元測試覆蓋：重送同 id 不增加列數；不同 id 仍寫入；冷啟動後仍能辨識檔內既有 id

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-capture`: 新增／強化「per-chat JSONL append 對 `(thread_id, message_id)` 冪等」需求

## Impact

- Affected specs: `inbox-capture`
- Affected code:
  - Modified: `src/inbox/store.rs`, `src/telegram_user/receive.rs`（若需依略過結果調整回傳／log）
  - New: （可選）`src/inbox/dedup.rs` 若索引邏輯自 store 抽出
  - Removed: (none)
