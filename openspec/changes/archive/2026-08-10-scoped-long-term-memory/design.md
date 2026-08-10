## Context

`memories` 表（08-09 change `explicit-long-term-memory` 引入）目前是全站單一清單：`id`、`content`、`created_at`、`updated_at`，`add`/`list`/`remove` 一律作用於整張表，不分 chat 或 thread。當時 design.md 的 non-goal 明確排除 per-chat/thread 分片，理由是「單人 gateway，第一版全站單一清單」，並在 Risks 留下退路：「若痛再另 change 加 scope」。

現況使用後發現記憶有兩種性質：跨所有 chat 都成立的全域偏好（例如「回覆要短」），以及只跟特定 thread 上下文相關的約定（例如某個專案 thread 的臨時規則）。全域清單讓後者外洩到不相關的 chat/thread。`memories` 表目前無任何資料，可直接改 schema 而不需 backfill。

`schedules` 表已有 `chat_id`（必填）+ `message_thread_id`（nullable，NULL 代表整個 chat）的既有 pattern 可參照。

## Goals / Non-Goals

**Goals:**

- `memories` 表加入 nullable `chat_id`、`message_thread_id`，`chat_id IS NULL` 表示全域。
- MCP 寫入/刪除（`memory_add`/`memory_remove`）權限收斂為「只能作用於呼叫當下的 chat/thread」，不能碰全域，對稱既有的「大腦不可濫用 memory_add 塞垃圾」顧慮，避免污染範圍從單一 thread 擴大成全站。
- Slash `/remember add` 新增 `--global` flag 作為升級全域記憶的唯一入口；`/remember remove` 保留可刪除任何 list 可見 id（全域或當前 scope）的既有彈性。
- `memory_list`／session 開場注入／live-add 通知（`notify_memory_added`）三處讀取路徑，統一改為「全域 + 呼叫當下 chat/thread」的過濾規則。
- 筆數上限（`MEMORY_MAX_COUNT`）由 50 調整為 100，且改為 per-scope 計數，避免不同 chat/thread 互相排擠額度。

**Non-Goals:**

- 不實作「整個 chat 不分 thread」的第三檔 scope UX（不新增 `--chat` flag）。schema 用 nullable `message_thread_id` 保留這個中間檔的資料能力，但本次不開放對應的寫入/查詢介面。
- 不做跨 thread 的管理員視角查詢（例如列出「其他 thread 有哪些記憶」）。
- 不改變既有的 session 注入時機規則：仍只有 `is_main_chat` 才注入記憶，task topic 完全不注入（不論全域或 thread-scoped）。
- 不做既有資料的 backfill migration（表目前是空的）。
- 不改變 `MEMORY_MAX_CHARS`（單筆 800 字元上限維持不變）。

## Decisions

### Schema：`chat_id`/`message_thread_id` 為 nullable，比照 `schedules` 表 pattern

新增兩欄皆可為 NULL；`chat_id IS NULL` 恆代表全域，此時 `message_thread_id` 也必為 NULL（寫入時強制成對設定，不允許 `chat_id` 為 NULL 但 `message_thread_id` 有值的組合）。

替代方案：另開一張 `global_memories` 表跟 thread-scoped 記憶分表存放。捨棄原因：CRUD、上限計算、注入格式化邏輯都要重複實作兩份，且既有 `schedules` 已驗證同一張表用 nullable 欄位分層的作法可行，不需要引入新模式。

### MCP 寫入/刪除範圍收斂為「僅當前呼叫 scope」，全域升降級只走 slash

`memory_add`（MCP）一律以呼叫當下的 `chat_id`/`message_thread_id` 寫入，不接受呼叫端指定全域。`memory_remove`（MCP）只能刪除 `chat_id`/`message_thread_id` 與呼叫當下完全相符的列，無法刪除全域或其他 thread 的記憶。

替代方案：讓 MCP `memory_add` 接受一個 `scope` 參數，由大腦自行判斷要不要寫全域。捨棄原因：全域記憶影響所有 chat，錯誤判斷的代價比誤寫單一 thread 高得多；比照既有「MCP 不可濫用塞垃圾」的顧慮，全域層級的增刪應限定人類經 slash 明確操作。

### Slash `/remember remove` 不做 scope 保護，能看到就能刪

`/remember list` 的顯示範圍本身已收斂為「全域 + 當前 chat/thread」（見下），因此使用者在任何 thread 執行 `remove` 時，能操作的 id 上限就是這個可見範圍；不再疊加額外的全域刪除確認機制。

替代方案：全域記憶的刪除要求額外 `--global` 確認或限定在特定管理 thread 執行。捨棄原因：list 已標示每筆是否為全域，資訊足夠使用者判斷；telebrain 是少數人使用的 bot，額外保護機制的複雜度大於降低的誤刪風險。

### 讀取路徑（list／注入／live 通知）統一過濾規則：全域 + 呼叫當下 scope

`memory_list`（MCP 與 slash 皆同）、新 main-chat session 開場注入、`memory_add` 成功後的 live-session 通知，三處都改用同一條規則：`chat_id IS NULL OR (chat_id = ? AND message_thread_id = ?)`（session 注入與 live 通知額外要求目標 session 本身是 `is_main_chat`）。

live-add 通知額外分流：新增的記憶若為全域，維持既有行為——廣播給所有目前 live 的 main-chat session；若為 thread-scoped，只通知「chat_id/message_thread_id 與該記憶完全相符、且本身是 live 的 main-chat session」的那一個 session（若該 session 不存在或非 live，則不發送任何通知）。

替代方案：thread-scoped 記憶新增時也廣播給所有 main-chat session，只是內容加註「僅供 XX thread」。捨棄原因：广播行為本身就違反 scope 隔離的目的——不相關 chat 的使用者仍會被打擾且看到與自己無關的上下文。

### 上限：由 50 調整為 100，且改為 per-scope 計數

`MEMORY_MAX_COUNT` 常數值改為 100。`add_memory` 內的計數查詢從 `SELECT COUNT(*) FROM memories` 改為依 scope 過濾：全域寫入時 `WHERE chat_id IS NULL`；thread-scoped 寫入時 `WHERE chat_id = ? AND message_thread_id = ?`。

替代方案：維持全站共用一個計數上限。捨棄原因：scope 分離後若額度仍共用，會出現「某個吵鬧的 thread 寫滿額度，導致其他 thread 或全域都無法新增」的互相干擾，違背分 scope 的本意。

## Implementation Contract

**Behavior**

- 呼叫 MCP `memory_add` 時，新記憶的 `chat_id`/`message_thread_id` 一律等於呼叫當下的 chat/thread；沒有參數可以指定全域。
- 呼叫 MCP `memory_remove` 時，若目標 id 的 `chat_id`/`message_thread_id` 與呼叫當下不完全相符（包含目標是全域記憶的情況），回傳「找不到」錯誤，不刪除任何列。
- `/remember add <文字>` 寫入呼叫當下 chat/thread；`/remember add --global <文字>` 寫入 `chat_id=NULL, message_thread_id=NULL`。
- `/remember list`、MCP `memory_list` 回傳的每一列包含是否為全域的標示（例如格式化輸出時加 `[全域]` 前綴），且只包含「全域」與「呼叫當下 chat/thread」兩類，不包含其他 thread 的記憶。
- `/remember remove <id>` 可刪除任何在當前呼叫 scope 的 `list` 結果中出現的 id，無論該筆是否為全域。
- 新 main-chat session 開場注入的記憶清單，內容為「全域 + 該 session 自己 chat/thread」的記憶；非 main-chat session（task topic）不注入，維持既有規則不變。
- `memory_add` 成功後：若新記憶為全域，所有目前 live 的 main-chat session 都收到既有格式的靜默通知；若為 thread-scoped，僅當「與該記憶 chat_id/message_thread_id 完全相符」的 session 目前是 live 的 main-chat session 時，才收到通知，否則不通知任何 session。
- 單一 scope（全域，或某個 chat/thread）內的記憶筆數達到 100 筆時，該 scope 內的新增操作被拒絕並回傳既有的上限錯誤字串；其他 scope 的新增不受影響。

**Interface / data shape**

- 表 `memories(id, content, chat_id, message_thread_id, created_at, updated_at)`；`chat_id`/`message_thread_id` 皆為 nullable TEXT，語意比照 `schedules` 表同名欄位。
- `UserDataStore::add_memory` 簽名新增 `chat_id: Option<&str>`、`thread_id: Option<&str>` 參數。
- `UserDataStore::list_memories` 簽名新增 `chat_id: Option<&str>`、`thread_id: Option<&str>` 參數，用於過濾；`MemoryRow` 新增欄位標示該列是否為全域（例如 `is_global: bool`）。
- `UserDataStore::remove_memory` 簽名新增 `chat_id: Option<&str>`、`thread_id: Option<&str>` 參數，SQL 條件同時比對 `id` 與這兩個 scope 欄位（slash 呼叫時傳入「目標記憶實際的 scope」而非固定值，因為 slash 允許跨 scope 刪除——實作上 slash 的 remove 走「先查目標列的 scope 是否在當前可見範圍內，再刪除」的流程，而不是直接把當前 chat/thread 當作 SQL 過濾條件）。
- MCP `memory_add`/`memory_remove` 呼叫時的 `chat_id`/`thread_id` 來自 tool 呼叫當下已知的 session context（既有 `send_message` 等工具已有相同來源可參照）。
- `commands.rs` 的 `/remember add` 解析新增 `--global` flag（無值 boolean flag，出現即代表全域）。
- `brain.rs` 的 `inject_memories` 簽名新增 `chat_id: &str`、`thread_id: Option<&str>` 參數；`notify_memory_added` 簽名新增新記憶的 scope 資訊，依上述分流邏輯決定通知對象。
- `MEMORY_MAX_COUNT` 常數值由 `50` 改為 `100`；`MEMORY_MAX_CHARS`（800）不變。

**Failure modes**

- 內容空白、超過長度、該 scope 已達筆數上限 → 沿用既有錯誤字串格式，不寫入。
- MCP `memory_remove` 目標 id 存在但 scope 不符（例如試圖刪除全域記憶或其他 thread 的記憶）→ 回傳與「id 不存在」相同的錯誤訊息，不洩露該 id 屬於其他 scope 的事實。
- Slash `/remember remove` 目標 id 不在當前可見範圍（既非全域也非當前 thread）→ 同上，視同 id 不存在。
- live 通知發送失敗（session 已非 live 等）→ 記 log，不影響 DB 寫入結果。

**Acceptance criteria**

- `userdata.rs` 單元測試：`add_memory`/`list_memories`/`remove_memory` 依 scope 參數正確隔離；per-scope 上限（全域滿 100 不影響某 thread 新增，反之亦然）。
- `mcp/tools.rs` 單元測試：`memory_add` 無法寫入全域（不論如何呼叫都落在呼叫當下 scope）；`memory_remove` 對非當前 scope 的 id 回傳「找不到」。
- `commands.rs` 單元測試：`/remember add --global` 解析出全域旗標並寫入 NULL scope；`/remember add`（無 flag）寫入當前 chat/thread；`/remember remove` 可刪除全域或當前 thread 的 id。
- `brain.rs` mock 測試：`is_new` 一般對話注入的記憶清單只包含全域 + 當前 chat/thread；task topic 仍不注入；全域新增觸發所有 live main-chat 通知，thread-scoped 新增只觸發相符的那一個。

**Scope boundaries**

- In：schema 變更、`userdata`/MCP/`/remember`/`brain.rs` 注入與通知邏輯的 scope 過濾、上限調整為 100 且 per-scope。
- Out：「整個 chat 不分 thread」中間檔的 UX、跨 thread 管理視角查詢、session 注入時機規則本身的變動、既有資料 migration。

## Risks / Trade-offs

- [MCP `memory_remove` 對非本 scope 的 id 一律回「找不到」，可能讓使用者誤以為記憶不存在而重複嘗試] → 這是刻意的資訊隱藏（避免洩露其他 chat/thread 有哪些記憶 id），使用者仍可用 slash `/remember list` 看到自己 scope 內可操作的完整清單。
- [per-scope 上限 100 筆 × 多個 thread，長期下來總資料量會比全站共用 100 筆時大很多] → 可接受；`memories` 是輕量表，且原始設計就沒有把「總資料量」當作限制目標，限制目的是「避免大腦濫用塞垃圾到單一 scope 影響該 scope 的可用性」。
- [slash `/remember remove` 允許跨 scope 刪除，若使用者在錯誤的 thread 操作，可能誤刪全域記憶] → 沿用既有 08-09 change 對誤刪風險的判斷（單人/少數人使用，不加保護機制），list 已標示 `[全域]` 供判斷。

## Migration Plan

- 直接修改 `schema.sql` 的 `memories` `CREATE TABLE` 定義加入兩個 nullable 欄位；因表目前無資料，不需要 `ALTER TABLE`／backfill 腳本。
- 回滾：若需要退回單一清單語意，可直接忽略新增欄位（視為恆為 NULL）並還原程式邏輯；因無既有資料，回滾不涉及資料遺失風險。
