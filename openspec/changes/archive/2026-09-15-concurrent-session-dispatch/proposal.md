## Why

`src/main.rs` 的主訊息迴圈目前對每則進來的訊息都是 inline `.await` 完整跑完 `route()`（含呼叫 agent 的 `Brain::handle`）才去拉下一則——不論訊息來自同一個 chat 的不同 topic，還是完全不同的 chat，全部共用同一個全域序列佇列。使用者觀察到的現象是：一個 session 在跑一輪較長的 agent 對話時，其他 chat／topic 的新訊息會完全卡住，直到前者處理完畢才被看到。`src/brain.rs` 的 `SessionSlot` 其實早就有 per-session 的 `lock: AsyncMutex<()>` 與 `is_busy()` 判斷，但因為外層從未真正平行呼叫，這套機制目前形同虛設。這次補上「依 session 平行分派」，讓既有的 per-session 鎖發揮原本設計的作用。

## What Changes

- `src/main.rs` 主迴圈收到訊息後，凡是會走到 `self.brain.handle()` 的路徑（一般聊天訊息、`route_in_thread` 內部呼叫），改用 `tokio::spawn` 分派成獨立 task 執行，讓不同 session 可以平行處理；`route()` 開頭的 admin-only slash 指令處理維持在主迴圈內同步執行，不 spawn。
- 原本「`route()` 回傳 `Err` 時記 log 並回覆使用者錯誤訊息」的邏輯，整段搬進 spawn 出去的 async block 內自行處理，不再透過主迴圈的 `Result` 回傳值處理。
- 新增 shutdown 時的 drain 邏輯：收到終止訊號後，先停止從訊息串流拉新訊息，對已經 spawn 出去、還在執行中的 task 給予一個新訂的固定逾時（60 秒）等待自然完成；逾時後不強制中斷，直接讓剩餘 task 隨 process 退出而中止。

## Non-Goals

（本次會建立 design.md，範圍排除與拒絕方案記錄在 design.md 的 Goals / Non-Goals 一節，此處留空。）

## Capabilities

### New Capabilities

- `concurrent-session-dispatch`: 主訊息迴圈依 session（chat_id + thread_id）平行分派處理、session 內序列化、spawn task 自行處理錯誤回覆、shutdown drain 逾時行為。

### Modified Capabilities

(none)

## Impact

- Affected specs: `concurrent-session-dispatch`（新增）
- Affected code:
  - Modified: `src/main.rs`（主迴圈 spawn 分派、錯誤處理下放、shutdown drain 邏輯與 60 秒逾時常數）
