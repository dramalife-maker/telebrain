## Why

grammers 在 `catch_up: true` 下會於 `UpdateStream` 內部 buffer 超過 `update_queue_limit`（預設 100）時直接丟棄 updates。日誌顯示重啟／重連後幾乎都會出現 `updates were dropped`。單純把 100 改成 1000 無法解決「泵浦被啟動工作與 JSONL IO 堵住、背壓點在庫內部且靜默丟訊」的結構問題。

## What Changes

- 將 MTProto update 抽流（pump）與 inbox 寫入（consumer）分離：pump 只做 `next`＋映射＋送入應用層 channel；whitelist／JSONL append／去重在 consumer
- 調整啟動順序：不讓 `list_dialogs`（或同等慢工作）擋住第一次抽 update
- 訂定 catch_up 下的 queue 契約：不以拍腦袋加大預設 100 當唯一手段；背壓與可觀測丟棄（若有）落在應用層，避免 grammers 靜默 drop
- 保留既有 session 閘門、supervision、capture 規則

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `mtproto-receive`: 要求 update 消費不得因同步 inbox IO／啟動側載工作導致 grammers 內部 queue 靜默丟訊；明確 pump／consumer 與 queue 契約

## Impact

- Affected specs: `mtproto-receive`
- Affected code:
  - Modified: `src/telegram_user/receive.rs`, `src/main.rs`（若 spawn／DI 需配合）
  - New: （可選）`src/telegram_user/pump.rs` 若抽流邏輯自 receive 拆出
  - Removed: (none)
