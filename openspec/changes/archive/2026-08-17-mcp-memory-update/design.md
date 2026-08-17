## Context

長期記憶已有 `memories` 表、`/remember add|list|remove`、MCP `memory_add|list|remove`，以及桌面用的無 scope 限制 `update_memory`。Brain 只能刪再建才能改內容；slash 也沒有 update。本變更把 in-place update 接到 MCP 與 `/remember`，scope 規則分別對齊既有 remove 行為。

## Goals / Non-Goals

**Goals:**

- MCP `memory_update`：只能更新呼叫 session 自己的 thread-scoped 列
- `/remember update <id> <文字>`：可更新 list 可見範圍（全域 + 目前 chat/thread）
- 內容驗證與既有 add／桌面 update 相同（trim 空、最大字數）；不改 scope 欄位
- 成功後靜默通知受影響的 live main-chat（語意對齊 add notify）
- allowlist、permission titles、briefing 納入 `memory_update`

**Non-Goals:**

- 不讓 MCP 改全域或其他 thread 的記憶
- 不改桌面 memory API 的既有無 scope 限制行為
- 不提供「把 thread 記憶升成全域／搬 thread」的 scope 遷移
- 不改 max count／max chars 上限數值

## Decisions

### Scoped store update 對齊 remove_memory

新增（或擴充）帶 viewer scope 的 update：`exact_scope_only=true`（MCP）只允許非全域且 `(chat_id, message_thread_id)` 完全相符；`false`（slash）允許 `memory_visible_to` 可見列。未知 id 或不可見 → 與 remove 相同的 not-found／失敗語意，不插入新列。桌面繼續呼叫既有無 scope 的 `update_memory`。

### MCP 與 slash 的權限不對稱保留

與現況一致：MCP 不能動全域；admin slash 可以動可見的全域列。不在此變更統一兩邊。

### 更新成功後通知 live main-chat

對齊 `notify_memory_added`：全域更新通知所有 live main-chat；thread-scoped 只通知相符 session。文案區分「更新」與「新增」。非 main-chat 不通知。

### 不另開 capability spec

行為落在既有 `explicit-long-term-memory` delta；不新增平行 capability 目錄。

## Implementation Contract

**Behavior**

- Brain 呼叫 `memory_update(memory_id, content, chat_id, thread_id)`：自己的 thread-scoped 列 content 被替換；全域／他 thread／未知 id → 與 `memory_remove` 相同的找不到錯誤；空／過長 → 錯誤且列不變
- Admin `/remember update <id> <文字>`：可見列可更新；不可見／未知 → 與 remove 相同錯誤語意
- 成功更新後，相符的 live main-chat 收到含新 content 的靜默 prompt；topic session 不收

**Interface**

- MCP tool 名：`memory_update`；參數至少 `memory_id`、`content`，加上既有 memory tools 的 `chat_id`／`thread_id` 注入慣例
- Store：scoped update API（命名由實作決定）回傳成功／NotFound／Empty／TooLong／Db，與既有 `MemoryUpdateError` 對齊或擴充
- Slash：`RememberCmd` 增加 `Update { id, content }`；USAGE／help 文字更新

**Failure modes**

- 空／whitespace-only、超過 max chars：拒絕，列不變
- 不可見或未知 id：拒絕，語意同 remove not-found
- DB 錯誤：表面錯誤字串，不部分寫入

**Acceptance criteria**

- Unit／integration：scoped update 成功、拒絕全域（MCP）、拒絕他 thread、拒絕空／過長、slash 可更新可見全域
- MCP tool 出現在 allowlist 與 `permission_titles`
- Briefing 字串提到 `memory_update`
- `cargo test` 涵蓋上述路徑（TDD：先紅後綠）

**Scope boundaries**

- In：MCP、slash、store scoped update、notify、briefing／allowlist／README
- Out：桌面 API 行為變更、scope 遷移、改上限常數

## Risks / Trade-offs

- [Risk] Brain 誤改約定 → Mitigation：只能改自己 thread；全域仍僅 admin／桌面
- [Risk] Notify 與 add 重複實作漂移 → Mitigation：抽共用 helper 或平行對稱函式並用測試鎖文案／scope
- [Trade-off] MCP／slash 權限不對稱 → 與 remove 既有契約一致，降低學習成本
