## Why

別人常在 Telegram 私訊或群組直接向使用者交代事情，目前要靠手動轉發進 bot 才進得了 telebrain。需要可選的 user client 監聽路徑，把白名單對話先收成 inbox，再定時消化成待確認的 mytodo 與可檢索摘要，讓秘書行為不必依賴即時轉發。

## What Changes

- 新增可選的 Telegram user client（MTProto）登入與 session 生命週期；未設定則整包 inbox 秘書關閉，既有 bot／brain 不受影響
- 白名單監聽（DM／群組分開；空白名單＝不聽）；群組須 @使用者或回覆使用者訊息才寫入
- 每個 chat 一份 JSONL（行內含 `thread_id` 區分 forum topic；含群組／頻道 `chat_title`，有則寫 topic `thread_title`）：記錄 inbound 與使用者 outbound；媒體只存 metadata
- 顯示名稱：收訊時能取得就寫入；digest 時對缺名的 chat／topic 再解析一次
- 內建定時 digest job（時刻存 SQLite，桌面設定頁與 MCP 可改；時區沿用 `scheduler_timezone`）
- 定時分析：你尚未回覆且模型判定為請求／任務 → 候選；推 bot 主場確認清單（inline 進 todo／略過）
- 確認後一律寫入個人待辦（多行 `[inbox]` 模板含來源與名稱）；寫 **per `(chat_id, thread_id)`** 時段 summary（`inbox/summaries/<chat_id>/<thread_key>/<period_id>.md`）；brain 以 MCP 讀取
- 確認清單候選短標格式：`[<chat>] <sender>: <excerpt>`
- `captured`／`dismissed` 防重複；raw／summary 依保留策略裁切
- session 失效：重試後停用並告警

## Capabilities

### New Capabilities

- `telegram-user-client`: 可選 MTProto user client 登入、session 保存、連線生命週期與停用告警
- `inbox-capture`: 白名單過濾、群組 mention／reply 門檻、per-chat JSONL 擷取與保留
- `inbox-digest`: 定時分析、名稱補齊、summary 產製、bot 確認清單、mytodo 寫入、inbox MCP 與狀態標記

### Modified Capabilities

- `settings-web-ui`: 設定頁新增 user client 登入、inbox 白名單（含從最近對話挑選）、digest 時刻與保留天數
- `settings-sqlite-store`: SQLite 持久化 inbox／user-client 相關設定（時刻、白名單、保留策略、啟用狀態）

## Impact

- Affected specs: `telegram-user-client`（新）、`inbox-capture`（新）、`inbox-digest`（新）、`settings-web-ui`、`settings-sqlite-store`
- Affected code:
  - New: `src/inbox/`（擷取、digest、狀態）、`src/telegram_user/`（MTProto client／auth／session）
  - Modified: `src/main.rs`、`src/lib.rs`、`src/db/schema.sql`、`src/db/settings.rs`、`src/db/store.rs`、`src/settings/page.html`、`src/settings/handlers.rs`、`src/settings/tests.rs`、`src/mcp/tools.rs`、`src/mcp/server.rs`、`Cargo.toml`
  - Related existing: `src/scheduler.rs`／`src/schedules.rs`（時區與定時模式可參考；digest 為內建 job 非使用者 `schedule_*`）、`src/db/userdata.rs`（`mytodo` 寫入）、`src/chat/telegram.rs`（bot 主場送確認訊息／callback）



