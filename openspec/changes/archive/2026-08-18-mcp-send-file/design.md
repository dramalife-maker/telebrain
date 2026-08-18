## Context

`send_message` 把 `{text, format}` 放進 process 內 `ReplyRelay`，回合結束後 `fetch_relayed_reply` pop，再由 `ChatAdapter::send`／`edit` 送到 Telegram。工具不直接打 Bot API。同一 `(chat_id, thread_id)` 第二次 `put` 會蓋掉第一次。大腦佔位訊息先送 `…` 再 `edit` 成回覆——檔案不能靠 edit 變成 document。大腦沒有讀檔工具；worker 有專案 cwd。Telegram Bot 一般檔案上限 50MB。任意路徑會讓 agent 把 `config.yaml` 或家目錄檔案送出去。

## Goals / Non-Goals

**Goals:**

- MCP `send_file` 讓機器人把本機檔送到目前 chat／thread
- 與 `send_message` 共用 relay 與 chat_id／thread 規則
- 路徑限制在已註冊專案內
- 同一回合可文字 + 多檔

**Non-Goals:**

- 不拆 `sendPhoto`／`sendAudio`／`sendVideo`
- 不傳遠端 URL、不在 JSON 裡塞檔案位元組
- 不讓大腦／MCP 讀專案外的檔
- 不改 `send_message` 的 format 規則
- 不做桌面 UI

## Decisions

### send_file 走同一條 relay

工具參數：`chat_id`（必填）、`thread_id`（可選，正規化與 `send_message` 相同）、`path`（必填）、`caption`（可選）。成功回「已排入檔案。」失敗回錯誤字串、不 throw。不重驗 `chat.allowed`。不在工具內呼叫 Telegram。

`RelayedReply` 增加 `files: Vec<RelayedFile>`（`path`、`caption`）。`send_message` 仍蓋寫該 key 的 `text`／`format`，保留已排入的 files。`send_file` 在該 key 上 append 一個 file；若尚無 entry 則建立空 text、`format=plain`。`pop` 一次取走文字與全部檔。HTTP JSON 多 `files` 陣列。

### 路徑必須在已註冊專案內

canonicalize 後必須是普通檔（不是目錄）。resolved path（去掉 Windows `\\?\`）必須以某個 **enabled** 專案的 canonicalize path 為前綴。不存在、不是檔、不在專案下：工具回錯誤、不進 relay。相對路徑：canonicalize 失敗就拒絕，要求 agent 傳絕對路徑。大小 > 50×1024×1024 位元組：拒絕。caption 超過 Telegram 1024 字元：截斷。

### ChatAdapter 新增 send_file

`send_file(conversation_id, path, thread_id, caption) -> Result<String, ChatError>`（回傳 message id）。Telegram 實作 `sendDocument`（`InputFile` 讀本機檔），帶 `message_thread_id` 與 caption。不依副檔名改用 Photo。

### 回合結束後的送出順序

大腦：先 `edit` 佔位。有文字用文字；只有檔則 edit 成固定短句（例如「已傳送檔案」），不要用「沒有回應」fallback。然後依序 `send_file`。某個檔失敗記 warn，其餘繼續。排程：`text` 非空或 `files` 非空即成功；兩者皆空才 `failed：agent 沒有呼叫 send_message`。成功時先送文字（若有）再送檔。briefing／排程提示寫明可 `send_file`。

### 摘要回合丟棄含檔的 relay

`summarize_before_close` 既有的 `fetch_relayed_reply` 會 pop 整筆（含 files），檔案也不會送到使用者。

## Implementation Contract

**Behavior:** worker 對專案內檔呼叫 `send_file` 後，該 chat／thread 收到 Telegram document（可有 caption）。專案外路徑被拒。只送檔的回合不會出現「沒有回應」文字（佔位改成短句）。排程只送檔算成功。

**Interface / data shape:**

- MCP `send_file`
- `RelayedReply.files`
- `ChatAdapter::send_file`
- `TOOL_NAMES` 含 `send_file`；`permission_titles` 涵蓋

**Failure modes:** 空 chat_id／空 path／非檔／不在專案／過大 → 工具錯誤字串。Telegram 送檔失敗 → log，不讓整輪文字回覆消失（文字已 edit）。

**Acceptance criteria:**

- 工具測試：合法專案檔進 relay；專案外／缺檔／過大被拒
- relay 測試：send_message 不清 files；多個 send_file 都在
- HTTP pop JSON 含 files
- 排程：只有 files 不算失敗
- 大腦：只有 files 不走 NO_REPLY_FALLBACK

**In scope:** MCP、relay、ChatAdapter／Telegram、brain 送出、scheduler、TOOL_NAMES、briefing／排程提示。

**Out of scope:** photo 專用 API、URL 下載、桌面、放寬專案外路徑。

## Risks / Trade-offs

- [Risk] 路徑前綴誤判（`/proj` 對上 `/proj-evil`）→ canonicalize 後用 `starts_with` 加上路徑分隔檢查
- [Risk] pop 與送出之間檔被刪 → send_file 失敗 warn，已 edit 的文字仍在
- [Risk] 50MB 仍可能被 Telegram 拒 → 預先擋，送出失敗再 warn

## Migration Plan

無 DB 遷移。回退：拿掉工具，舊 YAML／session 不受影響。

## Open Questions

（無）
