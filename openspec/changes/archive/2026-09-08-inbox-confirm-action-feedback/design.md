## Context

Digest 產出的「Inbox 待確認」訊息是一則文字訊息，加上一組 inline 鍵盤：每個候選佔一列，列上有「進 todo」與「略過」兩顆按鈕，`callback_data` 為 `inbox:add|dismiss:<chat_id>:<thread_key>:<message_id>`。

目前 `TelegramAdapter::handle_callback` 在辨識 callback 種類之前就先無文字地呼叫 `answer_callback_query`，之後才把 `InboxCallback` 交給註冊在 `inbox_handler` 的同步閉包，該閉包內部 `tokio::spawn` 執行寫入。因此：

- Telegram 一則 callback query 只能回答一次，而回答發生在處理之前，結果無從帶回。
- 回答不帶 `text`，Telegram 用戶端不顯示任何 toast。
- 訊息本體與鍵盤完全沒被改動，成功、重複、失敗三種結局在畫面上長得一樣。

`main.rs` 註冊的閉包在失敗時只寫 `tracing::error!`；`confirm_add` 已經是冪等的（`mark_status` 回傳 `Updated` / `AlreadyProcessed` / `NotFound`），也已經拿得到本地 todo 的 id，只是被 `.map(|_id| ())` 丟掉。

## Goals / Non-Goals

**Goals:**

- 操作者按下按鈕後，在 Telegram 介面上直接看得出這次動作的結局（成功並帶 todo 編號、已處理過、找不到、失敗）。
- 已處理的候選在鍵盤上留下永久可見的狀態，且不能被再次觸發。
- 失敗時保留原按鈕，讓操作者可以重試。
- 回饋的組裝邏輯是純函式，可在沒有網路與 Telegram Bot 的情況下測試。

**Non-Goals:**

- 不改動 digest 的分析、候選挑選、摘要或排程行為。
- 不改動 `callback_data` 既有 `add` / `dismiss` 兩種動作的欄位格式。
- 不引入 Notion `create_task`；inbox 路徑仍只寫本地 mytodo。
- 不做「復原」（把已 captured 的候選改回未處理）。
- 不改動 `ask` oneshot 的 callback 路徑與逾時語意。

## Decisions

### Inbox callback handler 改為回傳結果的非同步閉包

`inbox_handler` 型別由 `Arc<dyn Fn(InboxCallback) + Send + Sync>` 改為

```rust
pub type InboxActionFuture =
    std::pin::Pin<Box<dyn std::future::Future<Output = InboxActionResult> + Send>>;

inbox_handler: OnceLock<Arc<dyn Fn(InboxCallback) -> InboxActionFuture + Send + Sync>>,
```

`handle_callback` 對 inbox 分支改成 await 該 future 拿到 `InboxActionResult`，再一次性回答 callback query 並視結果編輯訊息。`ask` 與無法辨識的 callback 維持「立刻回答、不帶文字」。

替代方案是維持 fire-and-forget，改由 handler 自己送一則新訊息回報。否決原因：inbox 每天可能有數十個候選，每次按鈕都多一則訊息會把主場聊天室洗版，而且新訊息與原清單分離，看不出是對哪一項。

`confirm_add` 寫入 mytodo 的閉包型別由 `Result<(), String>` 改為 `Result<i64, String>`，成功時回傳本地 todo id；`confirm_add` 的成功回傳值改為帶出該 id，讓回饋文字能顯示編號。

### 動作結局以 `InboxActionResult` 列舉表達

在 Telegram adapter 定義供 handler 回傳的結局：

```rust
pub enum InboxActionResult {
    Added { todo_id: i64 },
    Dismissed,
    AlreadyProcessed,
    NotFound,
    Failed { reason: String },
}
```

`NotFound` 對應 `MarkOutcome::NotFound`（JSONL 裡找不到該三元組，或 `find_record` 找不到列）；`Failed` 涵蓋檔案 I/O 與 mytodo 寫入錯誤。adapter 只依這個列舉決定顯示，不需要知道 inbox 內部型別。

### 已處理的候選以狀態按鈕就地取代，不移除列

按下之後，把該候選那一列的兩顆按鈕換成單一顆狀態按鈕，文字為：

| 結局 | 狀態按鈕文字 |
| --- | --- |
| `Added { todo_id }` | `✅ 已加入待辦 #<todo_id>` |
| `Dismissed` | `⏭ 已略過` |
| `AlreadyProcessed` | `✔ 已處理過` |

狀態按鈕的 `callback_data` 為 `inbox:done:<chat_id>:<thread_key>:<message_id>`，因此需要在 `InboxCallbackAction` 增加 `Done` 變體，讓 `parse_inbox_callback_data` 認得它——否則會落到 `route_callback_data` 的 `Ask` 分支去查 `pending`。`Done` 不觸發任何寫入，adapter 直接回答 `這則已處理過`。

替代方案是把整列從鍵盤移除。否決原因有二：一是移除後列索引會位移，之後的 callback 無法再用列位置對回訊息本文的候選段落；二是移除會讓「我剛剛對這則做了什麼」的資訊消失。保留列並就地改文字同時解決兩者。

`NotFound` 與 `Failed` 不編輯鍵盤，按鈕維持可按以便重試。

### 以 `callback_data` 比對定位要改的鍵盤列

編輯時不依賴列的序號，而是掃描現有 `InlineKeyboardMarkup` 的每一列，找出任一顆按鈕的 `callback_data` 等於本次 callback 的 `data`，該列即為目標。找不到相符的列時不編輯（訊息可能已被別的流程改過），只回答 toast。

重建後的鍵盤透過 `edit_message_reply_markup` 送出。Telegram 對「內容完全相同」的編輯會回 `message is not modified` 錯誤；快速連按兩次時可能踩到，該錯誤以 debug log 吞掉，不視為失敗。

### 回饋文字與顯示方式

`answer_callback_query` 的文字由結局決定：

| 結局 | 回答文字 | 顯示方式 |
| --- | --- | --- |
| `Added { todo_id }` | `已加入待辦 #<todo_id>` | toast |
| `Dismissed` | `已略過` | toast |
| `AlreadyProcessed` | `這則已處理過` | toast |
| `NotFound` | `找不到這則訊息` | toast |
| `Failed { reason }` | `處理失敗：<reason>` | `show_alert`（彈窗） |

失敗用彈窗是因為 toast 幾秒就消失，操作者容易錯過需要重試的訊號。Telegram 對回答文字有 200 字元上限，組字時以字元數截斷並補上 `…`。

## Implementation Contract

**Behavior**

- 操作者在「Inbox 待確認」訊息按「進 todo」，且該三元組尚未標記：本地 mytodo 新增一筆 `[inbox]` 樣板內容，JSONL 標記 `captured`，Telegram 顯示 toast `已加入待辦 #<todo_id>`，該候選的按鈕列變成單一顆 `✅ 已加入待辦 #<todo_id>`。
- 按「略過」且尚未標記：JSONL 標記 `dismissed`，不建立 todo，toast `已略過`，按鈕列變成 `⏭ 已略過`。
- 對已標記為 `captured` 或 `dismissed` 的三元組再按任一動作：不重複建立 todo、不改變已存的 status，toast `這則已處理過`，按鈕列變成 `✔ 已處理過`。
- 按到狀態按鈕（`inbox:done:…`）：不做任何寫入，toast `這則已處理過`，鍵盤不變。
- JSONL 找不到對應列：toast `找不到這則訊息`，訊息與鍵盤都不變。
- 寫入過程出錯：彈窗 `處理失敗：<reason>`，訊息與鍵盤都不變，原按鈕仍可按。

**Interface / data shape**

- `InboxCallbackAction` 增加 `Done`；`parse_inbox_callback_data` 接受 `inbox:done:<chat_id>:<thread_key>:<message_id>`，欄位語意與 `add` / `dismiss` 相同。
- 新增公開列舉 `InboxActionResult`，變體為 `Added { todo_id: i64 }`、`Dismissed`、`AlreadyProcessed`、`NotFound`、`Failed { reason: String }`。
- `TelegramAdapter::set_inbox_handler` 接受 `Arc<dyn Fn(InboxCallback) -> InboxActionFuture + Send + Sync>`。
- 新增純函式：由 `InboxActionResult` 產生回答文字與是否彈窗、由 `InboxActionResult` 產生狀態按鈕文字（`NotFound` 與 `Failed` 回傳 `None` 表示不編輯鍵盤）、以及「給定既有 `InlineKeyboardMarkup` 與要比對的 `callback_data` 與狀態文字，回傳新的 markup」的重建函式（找不到相符列時回傳 `None`）。
- `confirm_add` 的 `add_todo` 參數型別改為 `impl FnMut(&str) -> Result<i64, String>`，成功路徑回傳的結果帶出該 id。

**Failure modes**

- `mark_status` 或 JSONL 讀寫錯誤 → `Failed`，訊息不動。
- mytodo 寫入錯誤 → `Failed`。此時 status 已被標為 `captured`，之後重按會得到 `這則已處理過`；這個既有的非原子性不在本次範圍內處理。
- `edit_message_reply_markup` 回 `message is not modified` → debug log，不改變已回答的 toast 結果。
- `edit_message_reply_markup` 其他錯誤 → warn log；toast 已經送出，不再補送第二次回答。
- callback query 沒有附帶可存取的原訊息 → 只回答 toast，跳過鍵盤編輯。

**Acceptance criteria**

- `cargo test` 通過，且包含以下新測試：`inbox:done:` 前綴解析成 `Done` 動作；五種 `InboxActionResult` 各自對應的回答文字與彈窗旗標；`Added` / `Dismissed` / `AlreadyProcessed` 產生狀態按鈕文字而 `NotFound` / `Failed` 不產生；鍵盤重建函式只換掉 `callback_data` 相符的那一列、其餘列原封不動，且 `callback_data` 都不相符時回傳 `None`。
- `src/inbox/confirm.rs` 既有測試改用回傳 id 的閉包後仍通過，`add_writes_structured_mytodo_and_marks_captured` 斷言取得的 id 與閉包回傳值一致。
- `cargo clippy --all-targets -- -D warnings` 無新增警告。

**Scope boundaries**

- 在範圍內：`src/chat/telegram.rs` 的 callback 路由與回饋、`src/inbox/confirm.rs` 的 `add_todo` 回傳型別、`src/main.rs` 的 handler 註冊。
- 不在範圍內：確認清單的產生（`src/inbox/pipeline.rs`）、候選挑選、摘要寫入、排程、MCP 觸發、`ask` oneshot 路徑。

## Risks / Trade-offs

- [同步回答讓 callback 回應時間取決於檔案改寫與 SQLite 寫入] → 兩者都是本機操作，實測遠低於 Telegram 對 callback query 的容忍時間；若 JSONL 大到讓改寫變慢，屬於 inbox 儲存層的獨立問題。
- [狀態按鈕保留在鍵盤上，長清單會一直維持整組按鈕] → 換來的是列索引穩定與歷史可見；候選數量本來就受 digest 上限約束。
- [`Failed` 之後 status 可能已標為 `captured` 而 todo 沒建立] → 既有 `confirm_add` 的行為，本次僅讓它從沈默變成彈窗可見，不改寫入順序。
- [handler 型別改動會讓所有 `set_inbox_handler` 呼叫端需要同步調整] → 呼叫端只有 `src/main.rs` 一處，測試以純函式覆蓋，不需要假的 handler。

