## Why

登入與 session 閘門就緒後，inbox 秘書仍缺「長駐 MTProto 收訊 → JSONL」這一環；白名單／mention／append 等純邏輯已在，但沒有 grammers update 迴圈把真實訊息接進來。

## What Changes

- 有有效 session 時啟動與 bot 並行的 grammers 長駐收訊迴圈；無 session 則不啟動
- 將 MTProto 更新轉成既有 `InboxRecord`，套用 DM／群組白名單與群組 mention-or-reply 門檻後 append JSONL（含本人 outbound、媒體 metadata、可取得的 title／thread_id）
- Session 暫時失敗走既有 supervision 重試／停用／主場告警語意
- 設定頁「最近對話」在已連線時改由 user client 列出真實對話（供白名單挑選）

## Non-Goals

（詳見 design.md）

## Capabilities

### New Capabilities

- `mtproto-receive`: grammers 長駐收訊、映射為 inbox 列並寫入 JSONL；連線時提供最近對話列表

### Modified Capabilities

- `inbox-capture`: 補上「真實 user-client 更新驅動擷取」與生命週期（啟動／停用／與 bot 並行）規範
- `telegram-user-client`: 補上「有效 session 時長駐 runtime」與失敗監督對擷取迴圈的約束

## Impact

- Affected specs: `mtproto-receive`（new）、`inbox-capture`（modified）、`telegram-user-client`（modified）
- Affected code:
  - New: `src/telegram_user/receive.rs`（或同等 runtime 模組）、更新→`InboxRecord` 映射
  - Modified: `src/main.rs`（掛載／abort 收訊 task）、`src/telegram_user/`、`src/inbox/capture.rs`／`runtime.rs`、`src/settings/state.rs`／handlers（`recent_dialogs_provider`）、可能 `Cargo.toml`
  - Depends on: parked／即將落地的 `grammers-user-client-login`（可重開 session）
