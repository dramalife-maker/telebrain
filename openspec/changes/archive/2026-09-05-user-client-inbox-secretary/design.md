## Context

telebrain 今日以 Bot API（teloxide）收送訊息：別人要進秘書流程，多半靠使用者手動 forward。User client（MTProto）可讀取本人帳號對話，但專案尚未整合。既有 `schedule_*` 是使用者排程跑 brain prompt；設定已在 SQLite + 桌面 `/settings` 頁。本變更要加一條可選的「inbox 秘書」管線：聽 → 緩衝 → 定時消化 → 確認後寫 mytodo。

## Goals / Non-Goals

**Goals:**

- 可選 MTProto user client；未登入則 inbox 功能關閉，bot／brain 行為不變
- 白名單擷取（DM／群組分開；空＝不聽）；群組需 @本人或 reply-to 本人
- per-chat JSONL（inbound + 本人 outbound；媒體僅 metadata；含 `thread_id` 與可取得的顯示名稱）
- 內建 digest job；時刻／保留天數在 SQLite，設定頁與 MCP 可改
- 定時產出：時段 summary 檔 + bot 主場確認清單；確認後結構化寫入 mytodo
- `captured`／`dismissed` 防重複；session 失效可恢復告警

**Non-Goals:**

- 即時每則訊息自動 `mytodo_add`（不做）
- 此路徑分流到 Notion／`create_task`（一律 mytodo）
- 語音轉寫、看圖、下載媒體本體
- 以 user client 取代 bot 當主要互動通道
- 把 digest 做成使用者可見的 `schedule_*` 列（內建 job，僅共用時區）
- 黑名單模式、空白名單＝全聽

## Decisions

### User client 與 bot 並行；inbox 以 session 有無為總開關

未完成 user client 登入（無有效 session）時，擷取與 digest 皆不啟動。Bot 繼續服務既有聊天。

替代：強制綁定 user client——拒絕，會讓未需要秘書的使用者無法只跑 bot。

### MTProto 函式庫採 Rust `grammers`（或同等純 Rust MTProto client）

與現有 Tokio／Rust 執行期同進程整合；session 檔存本機資料目錄，與 bot token 分開。具體 crate 版本在實作鎖定，須支援：登入（api_id／api_hash／手機碼／2FA）、收新訊、列最近對話、辨識本人 user id、解析 chat／channel／forum topic 顯示名稱。

替代：外掛 Python Telethon 子進程——拒絕，運維與 IPC 成本高。TDLib 動態庫——拒絕，發佈／綁定複雜。

### 擷取寫 per-chat JSONL；狀態標記可同檔或旁路 index

每個允許的 chat 一個 JSONL（路徑約定如 `inbox/chats/<chat_id>.jsonl`；forum 多 topic 仍同檔，靠行內 `thread_id` 區分）。每行至少含：`message_id`、`chat_id`、`thread_id`、方向（in／out）、sender、時間、文字或媒體 metadata、可選 `reply_to`，以及可取得時的 `chat_title`／`thread_title`。`thread_id` 對齊既有 bot 語意：forum topic 為 Telegram `message_thread_id` 字串；DM、非 forum 群組、General（省略或 `1`）為 `null`。`captured`／`dismissed` 以 `(chat_id, thread_id, message_id)` 為鍵持久化（同檔欄位或 `inbox/state.sqlite`／旁路 JSON）；digest 與按鈕 callback 共用此狀態。未回覆判斷亦限定同一 `chat_id` + `thread_id`。

替代：全部進主 SQLite——可行但大訊息量時膨脹；第一版用檔案緩衝、設定與狀態標記進 DB／狀態檔即可。

### 群組／頻道／topic 顯示名稱：收訊優先，digest 補齊

收訊寫入 JSONL 時，若 update／peer 快取已有群組名、頻道名或 forum topic 名，SHALL 一併寫入 `chat_title`／`thread_title`。若當下沒有名稱，仍寫入訊息列（名稱可空）。每次 digest 開始時，對本輪涉及的每個 distinct `chat_id`（以及需要 topic 名的 `thread_id`）若尚缺顯示名稱，SHALL 透過 user client 解析一次，供本輪 summary、確認清單與 mytodo 使用；解析結果可寫入本機名稱快取，供後續擷取重用。解析失敗時 fallback 為 chat id／thread id 字串，不阻斷 digest。

替代：僅在 digest 才查名稱——拒絕作為唯一策略，因收訊時常已有 title，多一次即時寫入可減少 API。僅收訊、digest 不補——拒絕，缺名時確認清單難讀。

### Digest 為內建 job，時刻存 SQLite

預設時刻 `12:30` 與 `20:00`（`scheduler_timezone`）。運算子以設定頁或 MCP（如 `inbox_schedule_get`／`inbox_schedule_set`）修改時刻列表與 raw 保留天數；不寫入 `schedules` 表。

替代：复用 `schedule_add`——拒絕，會與使用者排程混在一起且難保證狀態機。

### 分析在內建 job 內完成，不注入日常 brain session

Job：讀時段 JSONL → 補齊缺名 → 過濾「該則之後本人無 outbound（同 thread）」→ 模型判定是否為請求／任務 → 依 `(chat_id, thread_id)` 各寫一份 summary → bot 推主場確認訊息（每候選 inline：進 todo／略過）。

模型呼叫可走既有 agent／輕量 completion 路徑，但**不得**把整包 inbox 灌進使用者正在聊的 session transcript。

### 確認通道用 bot 主場 + callback

送出與按鈕走既有 bot（`group_id`／`home_thread_id`）。按下「進 todo」→ `mytodo_add` 結構化字串並標記 `captured`；「略過」→ `dismissed`。

### Summary 與候選顯示／mytodo 字串格式

**Summary 路徑：** `inbox/summaries/<chat_id>/<thread_key>/<period_id>.md`  
**thread_key：** 非 null 的 `thread_id` 字串；`thread_id` 為 null（DM／非 forum／General）時固定為 `_`。  
**period_id：** `{YYYYMMDD}-{HHmm}-{HHmm}`，時刻為該次 digest 視窗在 `scheduler_timezone` 的起迄（例：`20260905-1230-2000`）。

同一群組多個 topic 在同一 digest 時段 SHALL 各寫一份 summary，互不覆蓋。每個 `(chat_id, thread_id)` 在該時段至多一個檔。

**Summary 本文（UTF-8 Markdown）固定區塊（順序不可改）：**

```markdown
# Inbox summary

- chat_id: <id>
- chat_title: <title or id fallback>
- thread_id: <id or null>
- thread_title: <title or —>
- period_start: <ISO-8601 with offset in scheduler_timezone>
- period_end: <ISO-8601 with offset in scheduler_timezone>
- timezone: <IANA>
- generated_at: <ISO-8601 with offset>

## 時段摘要

<2–6 句自然語言，涵蓋本時段該 chat+thread 重點>

## 待確認請求

- <candidate_label> — from <sender_label>; thread <thread_label>; msg <message_id>
  （本輪提出給使用者確認的候選；若無則寫 `（無）`）

## 其他動態

- <可選短條列：已回覆脈絡、非任務動態；若無則寫 `（無）`>
```

**候選短標（確認清單每一項的標題／按鈕上方文字）`candidate_label`：**

`[<chat_label>] <sender_label>: <excerpt>`

- `chat_label` = `chat_title`，缺則 `chat_id` 字串  
- `sender_label` = 發送者顯示名，缺則 `@username`，再缺則 `未知`  
- `excerpt` = 原文（或 caption）取前 40 個 Unicode 字元，超出加 `…`；無文字媒體則用 `[photo]`／`[video]`／`[document:<name>]`／`[media]` 之一  
- 整串若超過 80 字元，截斷並加 `…`  
- `thread_label`（清單副列與 summary 用）= `thread_title`，缺則 `thread_id`，`thread_id` 為 null 時為 `—`

**確認訊息（bot 主場）骨架：**

```text
Inbox 待確認（<YYYY-MM-DD> <HHmm>–<HHmm> <timezone>）

1. <candidate_label>
   話題: <thread_label>
2. ...
```

每項附 inline「進 todo」「略過」。

**寫入 `mytodo_add` 的 `content`（固定多行，換行保留）：**

```text
[inbox] <chat_title_or_id> (<chat_id>)
thread: <thread_title_or_id_or_-> (<thread_id_or_null>)
from: <sender_label>
msg: <message_id>
---
<body>
```

- `thread:` 列在 `thread_id` 為 null 時仍保留，值為 `— (null)`  
- `<body>` = 完整原文／caption；無文字則與 excerpt 相同的媒體標記（可不截斷檔名）

### 白名單維護：設定頁手填 + 從最近對話挑選

SQLite 存 DM／群組兩類允許的 chat id。設定頁在 user client 已連線時可列出最近對話供勾選。

### 保留策略：天數上限 + 已處理可提早清

Raw JSONL 預設保留 30 天（可設定）；已 `captured`／`dismissed` 的列可在更短視窗刪除或標記可回收。Summary 檔保留較久（預設不少於 raw 天數，可另設）。

## Implementation Contract

- **Behavior**:
  - 無有效 user session → inbox 關閉；設定頁可登入。
  - 有 session → 僅白名單 chat 寫入 JSONL；群組訊息須 @本人或 reply-to 本人；DM 白名單內皆記（含本人 outbound）；能取得的 chat／topic 名稱一併寫入。
  - 到達設定時刻 → 對缺名 peer／topic 各解析一次 → 產出 summary 檔、向 bot 主場推確認清單；未確認不寫 mytodo。
  - 確認後 mytodo 含可回溯來源欄位（含 thread 與顯示名稱）；略過／已進 todo 者不再出現於後續 digest。
  - Session 連續失敗超過重試預算 → 停用 inbox、bot 主場告警、設定頁顯示需重登。
- **Interface / data shape**:
  - 設定：digest 時刻列表、raw／summary 保留天數、DM／群組白名單、user client 憑證／session 路徑狀態。
  - JSONL 行：JSON object（`message_id`、`chat_id`、`thread_id`（string 或 null）、`direction`、`from`、`date`、`chat_title?`、`thread_title?`、`text?`、`media?`、`reply_to?`、`status?`）。
  - Summary：路徑 `inbox/summaries/<chat_id>/<thread_key>/<period_id>.md`（`thread_key` = `thread_id` 或 `_`）；Markdown 區塊見 Decision「Summary 與候選顯示／mytodo 字串格式」。同一時段多 topic 各一檔、不互相覆蓋。
  - 候選短標／確認清單／`mytodo_add` content：同該 Decision 的 `candidate_label` 與多行 content 模板。
  - MCP：至少 `inbox_schedule_get`／`inbox_schedule_set`、`inbox_summary_get`（讀指定 chat、thread_key／thread_id、時段摘要）；可選白名單查改。
  - 設定 API：`/settings/api/*` 擴充 inbox／user-client 欄位；登入步驟用專用 endpoint（送碼／送 2FA）。
- **Failure modes**:
  - 未登入：靜默不擷取（非錯誤）。
  - 名稱解析失敗：該來源以 id 字串呈現，digest 其餘步驟繼續。
  - 分析模型失敗：該輪跳過寫 mytodo、記錄錯誤、主場通知失敗；不損壞 JSONL。
  - Callback 對已處理 id：冪等忽略。
- **Acceptance criteria**:
  - 單元測試：白名單／群組 mention-or-reply 門檻、thread_id 正規化、名稱收訊寫入與 digest 補齊、未回覆過濾、狀態標記、時刻解析（含時區）、無 session 時 job no-op。
  - 整合／手動：設定頁登入 → 白名單收訊進 JSONL → 調時刻觸發 digest → 確認清單可見群組／頻道名 → 按鈕進 mytodo／略過 → MCP 可讀 summary。
  - `cargo test` 涵蓋新模組；設定頁測試涵蓋新 API 欄位 round-trip。
- **Scope in**: user client、擷取、digest、名稱解析、確認、mytodo、設定／MCP、保留。
- **Scope out**: Notion 分流、媒體理解、userbot 代回、取代 bot。

## Risks / Trade-offs

- [User session 等同帳號金鑰；外洩風險高] → 本機檔權限、設定頁不回顯 session 內容、文件標明風險
- [Telegram 對自動化 user 帳號風控／限制] → 功能可選；失敗走停用告警；不實作積極掃全帳號
- [模型誤判任務／漏判] → 先確認再寫 mytodo；略過可標記
- [grammers／MTProto API 變動] → 隔離在 `src/telegram_user/`，便於替換
- [與 forward-FYR 路徑重疊] → 兩者並存：forward 仍即時進 brain；inbox 是被動秘書，不互相取代
- [digest 解析名稱增加 API 次數] → 每輪每個缺名 peer／topic 至多一次，並可快取

## Migration Plan

- 既有安裝：無 session → 行為不變。
- Schema／設定表 migration 在開庫時套用；預設 digest 時刻與 30 天保留。
- Rollback：停用／清除 session 即關閉功能；JSONL 可手動刪除。

## Open Questions

- 無（grill-me 已收斂；crate 精確版本實作時鎖定）




