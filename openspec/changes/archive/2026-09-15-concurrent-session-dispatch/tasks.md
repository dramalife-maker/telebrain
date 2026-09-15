## 1. 拆分 route()，抽出可 spawn 的訊息處理函式

- [x] 1.1 在 `src/main.rs` 新增一個不依賴 `&self` 的 async 函式（接收 `Arc<Brain>`、`Arc<TelegramAdapter>`、`Config`、擁有所有權的 `IncomingMessage`），內含原本 `route()` 第二段（mention 閘門檢查、`route_in_thread` 呼叫、`self.brain.handle` fallback）與原本主迴圈的錯誤記錄＋回覆邏輯（決策：Spawn 範圍：只有 route() 的一般訊息分支、一般訊息的錯誤處理整段搬進 spawned task；對應規格 Messages for different sessions are dispatched concurrently、Per-message dispatch failures are handled at the point of dispatch）。驗證：新增測試直接呼叫這個新函式（搭配 `src/brain.rs` 既有的 mock session/chat 基礎設施），斷言「錯誤情境下會記 log 並對正確的 chat_id/thread_id 回覆錯誤訊息」與「正常情境下會呼叫到 `brain.handle`」，`cargo test` 對應測試通過。
- [x] 1.2 `route()` 保留 admin 指令分支的同步處理，其餘部分改成建構出新函式所需的 owned/cloned 參數並回傳，不再自己 await 到底（對應規格 Admin commands remain synchronous scenario）。驗證：既有涵蓋 admin 指令的測試（如指令權限檢查相關測試）不變動仍全數通過。

## 2. 主迴圈改用 JoinSet 分派與回收

- [x] 2.1 `App::run` 新增區域變數 `session_tasks: tokio::task::JoinSet<()>`；`stream.next()` 分支在判定非指令訊息後，改用 `session_tasks.spawn(async move { ... })` 呼叫任務 1 抽出的新函式，取代原本的 inline `self.route(&msg).await`（決策：用 JoinSet 追蹤 spawned task；對應規格 Messages for different sessions are dispatched concurrently）。驗證：新增一個以 mock session 模擬「一個 session 刻意延遲、另一個立即完成」的整合測試（可以直接測新抽出的函式集合被平行呼叫時的行為，不需要整個 `App::run`），斷言延遲中的呼叫不阻塞另一個完成，測試通過。
- [x] 2.2 `select!` 新增 `Some(res) = session_tasks.join_next() => { ... }` 分支：`Err(err)`（panic）時 `tracing::error!` 記錄，`Ok(())` 不做額外處理（決策：用 JoinSet 追蹤 spawned task，僅用於 shutdown drain 與例行回收，不用於業務錯誤處理；對應規格 Dispatched message handling panics）。驗證：新增測試讓一個 spawn 進 `JoinSet` 的 task 故意 panic，斷言 `join_next()` 回傳 `Err`、且不影響 `JoinSet` 對其餘 task 的追蹤，`cargo test` 通過。

## 3. Shutdown／Apply 兩個路徑的 drain 邏輯

- [x] 3.1 新增共用函式（例如 `drain_session_tasks(session_tasks: &mut JoinSet<()>, timeout: Duration)`），邏輯為「在 `tokio::time::timeout` 內反覆 `join_next()` 直到回傳 `None`（全部完成）或逾時」；逾時時記一筆 log 並直接返回，不強制 abort 剩餘 task（決策：Shutdown drain：兩個收工路徑共用同一個 60 秒逾時邏輯；對應規格 Shutdown and apply-and-restart drain in-flight session work）。驗證：新增兩則單元測試——一則給一個會在逾時前完成的 task 確認函式在完成後立刻返回（不多等滿逾時）；一則給一個永遠不完成的 task（例如 `tokio::time::sleep(Duration::MAX)` 或永久 pending 的 future）確認函式在逾時後準時返回，`cargo test drain_session_tasks` 通過。
- [x] 3.2 在 `main.rs` 的 `RunEnd::Shutdown` 路徑（既有的 `dispatcher.abort()` 那串收尾之前）與 `RunEnd::Apply` 路徑（既有的 `dispatcher.abort()` 那串之前）各自呼叫一次 `drain_session_tasks`，逾時常數固定 60 秒（決策：Shutdown drain：兩個收工路徑共用同一個 60 秒逾時邏輯；對應規格 In-flight session finishes within the drain timeout、In-flight session exceeds the drain timeout、Apply-and-restart also drains in-flight sessions）。驗證：手動驗證——本機啟動 telebrain、觸發一則會讓 agent 跑超過幾秒的訊息，立刻送出 Ctrl+C，觀察 log 是否出現「等待 session task」相關訊息且 process 在該訊息回覆送出後才真正結束（或在 60 秒內結束）；並記錄於 PR 描述。

## 4. 迴歸驗證

- [x] 4.1 執行完整測試套件確認沒有破壞既有行為（決策：不設並行數量上限、不額外保證同 session 內訊息處理順序——這條決策沒有新增程式碼，此任務用既有測試佐證既有的 mention 閘門、`route_in_thread` 忙碌提示等行為不受影響）：`cargo test`，全數通過。
- [x] 4.2 執行 `cargo clippy --all-targets -- -D warnings` 確認新增程式碼通過既有 lint 規則，無新增警告。
