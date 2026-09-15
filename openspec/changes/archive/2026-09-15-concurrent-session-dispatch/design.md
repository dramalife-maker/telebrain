## Context

`src/main.rs` 的 `App::run`（約 720-791 行）目前用一個 `tokio::select!` loop 消費 `self.chat.listen()` 產生的單一訊息串流：`maybe_msg = stream.next() => { ... self.route(&msg).await ... }` 是 inline await，沒有 spawn，所以下一則訊息要等這一則完全跑完（包含呼叫 agent CLI 的 `Brain::handle`）才會被拉出來處理，不分 chat_id、thread_id。

`route()`（`main.rs:793`）內部分成兩段：
1. Admin-only slash 指令分支（開頭的 `commands::looks_like_command` 判斷）——同步、快、且部分指令涉及 App 生命週期層級操作。
2. 一般訊息分支：mention 閘門檢查（`self.config.chat.require_mention_for`）→ 若有 `thread_id` 先試 `route_in_thread()`（`main.rs:1043`）→ fallback 到 `self.brain.handle(msg)`。

`route_in_thread` 已經有一個值得注意的既有機制：呼叫前先 `self.brain.is_busy(chat_id, thread_id)`（`brain.rs:197`，靠 `slot.lock.try_lock().is_err()` 判斷），如果該 session 正忙，直接回覆「還在跑，等它回報完再說」，不會真的去搶鎖卡住。這代表「同一 session 收到第二則訊息時該怎麼反應」這件事，在有 `thread_id` 的路徑上其實已經設計好了，這次改動不需要重新發明。（沒有 `thread_id` 的一般聊天/DM 路徑目前沒有這層 is_busy 提示，會直接進 `brain.handle` 再卡在 `slot.lock`——這是既有行為，這次改動不處理、也不因為這次改動而變得更差或更好。）

`App` 的欄位裡，`chat: Arc<TelegramAdapter>`、`brain: Arc<Brain>` 都已經是 `Arc`，`config: Config` 有 `#[derive(Clone)]`——把 `route()` 第二段搬進 `tokio::spawn` 的 `async move` block 在型別上是可行的，不需要額外包一層 `Arc<App>`。

主迴圈的 `select!` 還有另外兩個會導致 runtime 收工的分支：
- `req = apply_rx.recv()`（`main.rs:756`）：使用者在設定頁按「套用並重啟」，直接 `return Ok(RunEnd::Apply { ... })`，跳過 loop 下方的收尾程式碼。
- `_ = shutdown_signal.as_mut()`（`main.rs:770`）：`break` 出 loop，走到 `main.rs:781-790` 的收尾（`dispatcher.abort()` 等一串）。

這兩個路徑都會讓 runtime 消失，因此都需要對「已經 spawn 出去、還在跑的 session task」做同樣的 drain 處理，不能只顧 `shutdown_signal` 這一條。

## Goals / Non-Goals

**Goals:**

- 讓不同 session（chat_id + thread_id 組合）的訊息可以平行處理，不再共用一個全域序列瓶頸。
- 同一 session 內的處理順序與序列化行為維持不變（靠既有的 `slot.lock`）。
- 兩個既有的收工路徑（`RunEnd::Shutdown` 與 `RunEnd::Apply`）都要正確等待在飛行中的 session task，逾時後才放棄。
- 長時間執行的 process（桌面 tray app 可能連續跑好幾週）不能因為這次改動而洩漏資源——已完成的 spawned task 必須被回收，不能無限堆積。

**Non-Goals:**

- 不改變 `route_in_thread` 既有的 `is_busy` → 友善提示這套機制，也不把它擴充到沒有 `thread_id` 的一般聊天/DM 路徑。
- 不對平行 session 數量設全域上限（不做 semaphore 限流）。
- 不對同一 session 內連續訊息的鎖等待順序做額外的 FIFO 保證機制——沿用 `tokio::sync::Mutex` 現有的等待佇列行為，且主迴圈本來就是依訊息到達順序逐一 spawn task，建立順序已經跟到達順序一致。
- 不變更 `scheduler.rs`、MCP 呼叫路徑——它們已經是各自獨立進入 `brain.handle()`（`scheduler.rs:892` 已經是 `tokio::spawn`），不受這次改動影響。
- 不新增或修改 `Brain`/`SessionSlot`/`is_busy` 的任何行為——這次改動完全在 `main.rs` 的分派層，既有的 per-session 鎖語意原封不動。

## Decisions

### Spawn 範圍：只有 route() 的一般訊息分支

`route()` 拆成兩段：admin 指令分支留在主迴圈同步執行；mention 閘門檢查、`route_in_thread`、`brain.handle` 這段搬進一個新的 async 函式（例如 `App::handle_message_task` 或等義命名），接收 `Arc<Brain>`、`Arc<TelegramAdapter>`（chat）、`Config`（clone 一份）與擁有所有權的 `IncomingMessage`，整個函式簽名不依賴 `&self` 生命週期，可以安全地被 `tokio::spawn(async move { ... })` 包住。

拒絕的替代方案：把整個 `route()`（含指令分支）都 spawn——指令處理涉及 admin 身分驗證與部分可能影響 App 生命週期的操作，跟一般訊息用同一套「平行、各自獨立」的處理方式沒有必要，也可能讓指令執行的可預期性下降。

### 用 JoinSet 追蹤 spawned task，僅用於 shutdown drain 與例行回收，不用於業務錯誤處理

主迴圈新增一個區域變數 `let mut session_tasks: tokio::task::JoinSet<()> = tokio::task::JoinSet::new();`，每次要處理一般訊息時改用 `session_tasks.spawn(async move { ... });` 取代直接 `tokio::spawn`。

這個 JoinSet 有兩個獨立用途，彼此不衝突：

1. **例行回收**：`select!` 新增一個分支 `Some(res) = session_tasks.join_next() => { if let Err(err) = res { tracing::error!(?err, "session task 異常結束（panic）"); } }`。這個分支的唯一目的是把已完成的 task 從 `JoinSet` 內部移除，避免長時間運行的 process 隨著訊息量增加而無限堆積已完成 task 的 metadata；它不處理業務邏輯錯誤（那些已經在 spawned task 內部自行處理並回覆使用者），只在真的發生 **panic** 時記一筆 log，讓這種原本會被靜默吞掉的情況至少可觀測。
2. **Shutdown drain**：在 `RunEnd::Shutdown` 與 `RunEnd::Apply`兩個收工路徑，對 `session_tasks` 呼叫一個共用的 drain 函式（見下一節），等待所有還在跑的 task 在逾時內自然結束。

拒絕的替代方案：不用 `JoinSet`、單純 `tokio::spawn` 後就地捨棄 `JoinHandle`——這樣完全沒有辦法在 shutdown 時得知還有哪些 task 在跑，也做不到 drain 逾時等待，違反 Goals 裡「兩個收工路徑都要正確等待在飛行中的 task」這一條。

### Shutdown drain：兩個收工路徑共用同一個 60 秒逾時邏輯

新增一個共用的私有 async 函式（例如 `drain_session_tasks(session_tasks: &mut JoinSet<()>, timeout: Duration)`），邏輯是「在 `tokio::time::timeout(60s, async { while session_tasks.join_next().await.is_some() {} })` 內盡量等所有 task 自然結束；逾時就直接跳出，不強制 `abort()` 剩餘 task——讓它們隨著 process 接下來的收尾（runtime 結束）自然中止」。

`RunEnd::Shutdown` 路徑：在 `main.rs:781` 那串既有的 `dispatcher.abort()` 等呼叫**之前**先呼叫這個 drain 函式。
`RunEnd::Apply` 路徑：在 `main.rs:759-768` 那段既有的 abort 序列**之前**先呼叫同一個 drain 函式（套用新設定重建 runtime 前，同樣不該讓在飛行中的 session 對話被硬生生切斷）。

60 秒是這次新訂的獨立常數，不與 `SUMMARY_TIMEOUT`（45 秒，用於完全不同的 session-summary 生成用途）掛鉤或對齊。

### 一般訊息的錯誤處理整段搬進 spawned task

原本 `main.rs:730-754` 那段「`route()` 回傳 `Err` 時記 log + 回覆使用者」的邏輯，搬進新的 `handle_message_task`（或等義函式）內部，成為該函式自己的收尾邏輯，不透過任何管道回傳給主迴圈。主迴圈的 `stream.next()` 分支之後只剩：解析出訊息 → 判斷是否為指令（指令走同步處理）→ 若非指令，`session_tasks.spawn(async move { ... 呼叫新函式 ... })`。

### 不設並行數量上限、不額外保證同 session 內訊息處理順序

維持先前訪談定案：自架單人/小群體情境下，真正同時觸發大量平行 session 的機率低，不引入 semaphore 限流；`tokio::sync::Mutex` 的等待佇列行為 + 主迴圈本來就依到達順序逐一 `spawn` 的建立順序，已經足以把「順序顛倒」的機率壓到可接受範圍，不另外設計 per-session FIFO 機制。

## Implementation Contract

**行為**：使用者對 chat A 傳訊息，agent 正在處理一輪較長對話時，chat B（或 chat A 的另一個 topic）傳來的新訊息會被立即開始處理，不需要等 chat A 那輪結束。使用者在有 `thread_id` 的 topic 裡對「正忙碌中」的 session 連續發第二則訊息時，行為不變（仍然是既有的「還在跑，等它回報完再說」提示，不會被這次改動影響）。收到 Ctrl+C 或設定頁「套用並重啟」時，process 會先給所有在飛行中的 session 對話最多 60 秒去自然完成，60 秒內沒完成的才會隨 process 收工而中止（不會刻意再等下去，也不會強制中斷已經在跑的 agent 呼叫）。

**介面／資料形狀**：
- `App::run` 內新增 `session_tasks: tokio::task::JoinSet<()>` 區域變數。
- 新增一個接收 `Arc<Brain>`、`Arc<TelegramAdapter>`、`Config`、`IncomingMessage`（擁有所有權）的 async 函式，內含原本 `route()` 第二段（mention 閘門、`route_in_thread`、`brain.handle`）與原本主迴圈的錯誤回覆邏輯；不依賴 `&self`。
- 新增一個 `drain_session_tasks` 函式（或等義），簽名接收 `&mut JoinSet<()>` 與逾時 `Duration`，回傳時保證要嘛所有 task 已完成、要嘛已達逾時上限。
- `select!` 新增一個 `session_tasks.join_next()` 分支，僅記錄 panic，不做其他事。
- `RunEnd::Shutdown` 與 `RunEnd::Apply` 兩處既有的 abort 序列前，各自插入一次 `drain_session_tasks` 呼叫，逾時常數固定為 60 秒。

**失敗模式**：
- 一般訊息處理失敗（`anyhow::Error`）：在 spawned task 內部記 log 並回覆使用者錯誤訊息，行為與現況文字內容一致，只是執行位置換了。
- 一般訊息處理 panic：`JoinSet::join_next()` 回傳 `Err(JoinError)`，不管是例行回收分支還是 drain 邏輯撞到，都只記 `tracing::error!` log，不讓單一 task 的 panic 影響主迴圈或其他 session。
- Drain 逾時：記一筆 log（例如「N 個 session task 未在逾時內完成，收工繼續進行」），process 照常往下走既有的 abort 序列。

**驗收標準**：
- 新增測試模擬「兩個不同 chat_id 同時各自進入 `brain.handle` 路徑等價的邏輯」，斷言其中一個被人工延遲（例如用一個會 `tokio::time::sleep` 的 mock session）不會阻塞另一個完成——可以用抽出來的 `handle_message_task`（或等義函式）搭配 `Brain`/`ChatAdapter` 的既有 mock 基礎設施（`src/brain.rs` 測試區已有大量 mock，例如 `prompts: Arc<Mutex<Vec<String>>>` 那類）直接測，不需要整個 `App::run`。
- 新增測試驗證 `drain_session_tasks`：給一個會在逾時前完成的 task，確認函式在完成後立刻返回（不多等）；給一個永遠不完成的 task，確認函式在逾時後準時返回。
- 手動驗證：本機跑兩個不同 chat/topic，一邊送一則會觸發較長 agent 回合的訊息，另一邊立刻送一則簡單訊息，確認後者能在前者結束前收到回覆。
- `cargo test` 全數通過；`cargo clippy --all-targets` 無新增警告。

**範圍邊界**：
- 範圍內：`main.rs` 主迴圈的分派機制、`route()` 的拆分、shutdown/apply 兩個路徑的 drain 邏輯、60 秒逾時常數。
- 範圍外：`Brain`/`SessionSlot`/`is_busy` 本身的行為；`route_in_thread` 的「忙碌提示」邏輯是否要擴充到無 `thread_id` 的路徑；並行數量限制；scheduler/MCP 呼叫路徑。

## Risks / Trade-offs

- [`Config` 每則訊息 clone 一份] → `Config` 是中等大小的純資料結構，一般聊天訊息量對單一自架使用者/小群體而言遠稱不上熱路徑，clone 成本可忽略；換取不用把 `route()` 的其餘部分也搬進 `Arc<App>` 這種更大的重構。
- [沒有並行數量上限，理論上惡意或異常大量訊息湧入會同時起很多 agent CLI process] → 這次刻意不處理（見 Non-Goals），因為目標場景是自架單人/小群體，真正的多租戶/防濫用場景不在這次範圍內；如果之後真的觀察到資源問題，屬於獨立的後續變更。
- [Drain 逾時後直接放棄，使用者可能收不到那輪對話的回覆] → 這是刻意的取捨：60 秒已經是相對寬鬆的等待，比起讓 shutdown 卡住不動，使用者體驗上「等關機」跟「這輪回覆没送到」相比，後者影響範圍更小、更可預期（比照現有的 apply/shutdown 也會 abort 其他背景任務的既有慣例）。

## Migration Plan

純程式碼改動，無資料庫或設定變更，無需資料遷移。部署方式與既有版本相同（重新編譯、重啟 process）。若上線後發現 drain 邏輯或 spawn 範圍有問題，回滾方式是還原 `main.rs` 這次改動的 commit，不涉及任何持久化狀態的相容性問題。
