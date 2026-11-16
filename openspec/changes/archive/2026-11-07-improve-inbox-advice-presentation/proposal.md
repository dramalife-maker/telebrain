## Why

Inbox 建議目前直接顯示聊天／話題 ID，分析內容也因 prompt 未指定語言而常用英文，操作者不易辨識來源與閱讀。使用者已確認以真實聊天室／話題名稱呈現來源，分析說明使用繁體中文，回覆草稿配合原對話語言。

## What Changes

- 保存來源聊天室／話題名稱，通知以「聊天室 › 話題」顯示；無話題時省略，查不到名稱才顯示 ID 與提示。
- 沿用個人帳號現有 ReceiveHub 連線、聊天室快照與名稱快取，補上有 timeout 的 Telegram 話題名稱查詢；名稱不經模型推測。
- Advice prompt 明確要求 summary、facts、questions、next_step 使用繁體中文，reply_draft 配合對話語言，保留專有名詞，並禁止宣稱已讀取連結內容。
- 補上舊資料庫遷移、舊批次 fallback、長名稱與通知長度的回歸測試。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`: 可讀來源名稱、語言契約及連結資訊邊界。

## Impact

- Affected code: `src/inbox/advice.rs`、`src/inbox/advice_store.rs`、`src/inbox/names.rs`、`src/telegram_user/receive.rs`、`src/db/schema.sql`、`src/db/store.rs`、`src/main.rs`、`README.md`。
- 沿用 grammers、SQLite 與現有 session，不新增依賴、設定面板或外部服務。
