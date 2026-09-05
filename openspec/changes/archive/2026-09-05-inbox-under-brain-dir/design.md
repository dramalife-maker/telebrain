## Context

大腦 cwd 為 `<data_dir>/.brain/`（`brain_workdir`）。Inbox 根目前是 `<data_dir>/inbox/`。運算子要求改為 `.brain/inbox/`。相對路徑片段 `chats/`、`summaries/`、`last_digest_end.utc` 不變；規格裡寫的 `inbox/summaries/...` 應理解為相對 inbox 根，根改掛在 `.brain` 下。

## Goals / Non-Goals

**Goals:**

- `inbox_root(data_dir) == data_dir/.brain/inbox`
- 新寫入一律進新路徑
- 舊 `<data_dir>/inbox` 若有內容且新根為空，啟動時一次性搬到新根（保留資料）

**Non-Goals:**

- 不搬 `telegram_user.session`、不改 SQLite、不改大腦 cwd 語意
- 不做雙寫長期相容；搬完後只讀新根
- 不改 JSONL／summary 內部格式

## Decisions

### inbox_root 改為 data_dir/.brain/inbox

單一函式 `inbox_root` 改 join `.brain` 再 `inbox`；所有呼叫端自動跟著走。

### 啟動時一次性遷移舊目錄

若 `data_dir/inbox` 存在且為目錄，且 `data_dir/.brain/inbox` 不存在或為空：rename／move 整個樹到新根。若新根已有檔案：不覆蓋，記 log，繼續用新根（運算子手動處理舊目錄）。

### 規格路徑語意

`inbox/chats/...`、`inbox/summaries/...` 仍表示相對 inbox 根的佈局；絕對位置為 `<data_dir>/.brain/inbox/...`。

## Implementation Contract

- **Behavior**: 新擷取／summary／last_digest 出現在 `.brain/inbox/`；符合條件時舊 `inbox/` 被搬過去。
- **Interface**: `inbox_root` 回傳 `.brain/inbox`；遷移輔助函式可測。
- **Failure modes**: 遷移失敗 → log error、仍嘗試使用新根（可能為空）；不刪舊目錄除非搬移成功。
- **Acceptance**: 單元測 `inbox_root` 路徑；遷移：舊有→新空則搬；新已有則不覆蓋。
- **Scope in**: 路徑＋一次性遷移。
- **Scope out**: session 檔、設定 DB、收訊邏輯。

## Risks / Trade-offs

- [跨磁碟 rename 失敗] → fallback copy＋刪除或明確錯誤 log
- [兩邊都有資料] → 不自動合併，避免覆蓋

## Migration Plan

升級後首次啟動自動搬；確認 `.brain/inbox` 有資料後可手動刪殘留舊目錄（若未被搬走）。

## Open Questions

- 無。
