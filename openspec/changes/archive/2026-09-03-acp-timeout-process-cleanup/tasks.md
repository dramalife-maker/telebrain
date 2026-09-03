## 1. Windows Job Object wrapper 執行檔

- [x] 1.1 新增 `src/bin/acp_shim.rs` 作為新的 Rust bin target（Cargo.toml 註冊）,`#[cfg(windows)]` 下實作設計決策「用 Windows Job Object wrapper 取代直接呼叫 CLI」：建立具名 Job Object 並設定 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`、以 `AssignProcessToJobObject` 把自己加入該 Job、用 `Stdio::inherit()` 轉發 stdin/stdout/stderr、spawn 命令列參數指定的目標指令並 `wait()`、以目標指令相同的 exit code 結束。驗證方式：手動執行 `acp_shim.exe <目標指令> <參數...>`,確認 stdio 透通（可用 echo 類指令驗證輸出一致）且 exit code 與直接執行目標指令相同。
- [x] 1.2 驗證「殺掉 wrapper 會連坐清掉整棵 process tree」——這是 Requirement: Timeout termination cleans up the entire process tree on Windows 的核心保證。撰寫一支測試/手動腳本：用 `acp_shim` 包裝一個會再衍生子行程的假指令（例如一個會 spawn 子 process 後 sleep 的測試用批次檔),對 `acp_shim` 的 pid 呼叫 `Child::kill()` 等價操作,確認 wrapper 本身與其衍生的子孫 process 全部消失（用 process 列舉確認,涵蓋「透過 `.cmd` 產生 `cmd.exe` 中介層」與「CLI 自己衍生子行程」兩種情境的 scenario）。

## 2. acp.rs 的 Timeout 保護（設計決策「兩段式 timeout：60 秒握手 / 10 分鐘單次執行」）

- [x] 2.1 `AcpAgent::start()` 建構 Windows 上的 `full_command` 時改成呼叫 `acp_shim`（把原本 `resolve_command` 解析出的目標指令與其參數,轉為 `acp_shim` 的命令列參數),非 Windows 平台維持原本直接呼叫不變。驗證方式：在 Windows 上觸發一次正常的 ACP session,確認 log 中 spawn 的第一層 process 變成 `acp_shim`,且 session 初始化與 prompt 執行行為與改動前一致（既有整合測試/手動排程觸發皆能成功完成）。
- [x] 2.2 實作 Requirement: Agent session initialization has a bounded timeout——保留 `tokio::spawn` 背景任務的 `JoinHandle`,把等待 `ready_rx` 的地方改用 `tokio::time::timeout(Duration::from_secs(60), ready_rx)`；逾時時 `abort()` 該背景任務並釋放連線,讓底層 process（`acp_shim`)被終止。驗證方式：新增單元測試,用一個「永遠不完成初始化」的假 ACP agent（測試用 mock/假指令),斷言 `start()` 在約 60 秒內（測試可注入更短的 timeout 常數）回傳逾時錯誤,而不是無限期掛住。
- [x] 2.3 實作 Requirement: A single prompt execution has a bounded timeout——把 `Command::Prompt` 送出後等待回應的 `block_task().await` 改用 `tokio::time::timeout(Duration::from_secs(600), ...)` 包裝,逾時時同樣終止底層 process。驗證方式：新增單元測試,用一個「握手成功但 prompt 永遠不回應」的假 ACP agent,斷言 prompt 呼叫在注入的短 timeout 內回傳逾時錯誤。
- [x] 2.4 確認「逾時當下剛好正常完成」的邊界情況不會 race——例如 `ready_tx`/`reply` 已經送出之後才觸發 timeout 分支時,不應該重複回報或 panic。驗證方式：新增單元測試模擬「回應在 timeout 觸發前一刻抵達」的時序,斷言呼叫端收到正常結果而非逾時錯誤,且無 panic。

## 3. AgentError::Timeout 與排程/工具錯誤訊息

- [x] 3.1 實作設計決策「逾時視為 `AgentError::Timeout`,不自動重試」——在 `src/agents/base.rs` 的 `AgentError` 新增一個逾時變體,攜帶「哪個階段逾時」（初始化握手／prompt 執行）與「逾時秒數」,並提供對應的中文 Display 訊息（例如「執行逾時（{phase}，超過 {secs} 秒無回應）」）。驗證方式：新增單元測試斷言該變體的 `to_string()` 輸出包含逾時秒數與階段描述。
- [x] 3.2 `scheduler.rs` 的 `fire`/`execute_now` 對逾時（新的 `AgentError` 變體）沿用既有 `report_failure` 呼叫,不新增特殊分支,確保排程自動觸發逾時時會照 Requirement: Schedule trigger failures are reported via chat, not silently persisted 的路徑送出失敗通知到 `chat_id`/`message_thread_id`。驗證方式：新增排程測試,模擬 agent 執行逾時,斷言 `FakeChat`（或等價測試替身)收到一則包含排程名稱的失敗通知,且排程的 `status`/`next_run` 未被改動。
- [x] 3.3 `mcp/tools.rs` 的 `schedule_execute` 對逾時錯誤回傳的字串,依 Requirement: Caller can force-execute an active schedule immediately without advancing lifecycle 的更新內容,明確包含「逾時」字樣、逾時秒數,以及「已終止並清理」的描述,取代目前依賴呼叫端自行臆測的情況。驗證方式：新增測試呼叫 `schedule_execute` 對一個模擬逾時中的 agent 排程,斷言回傳字串同時包含逾時秒數與「清理」相關字樣。

## 4. 整體驗證

- [x] 4.1 執行完整測試套件（`cargo test`),確認新增的 timeout／process 清理相關測試與既有排程、ACP 相關測試（`scheduler.rs`、`mcp/tools.rs`、`acp.rs` 對應測試模組）全數通過,沒有既有測試因為 Windows spawn 路徑改為透過 `acp_shim` 而 regression。
- [x] 4.2 在實際 Windows 環境手動觸發一次排程,模擬底層 CLI 卡死（例如暫時替換成一個永遠不回應的測試指令),確認：(a) 約 60 秒或 10 分鐘內收到逾時失敗通知,(b) 用 process 列舉工具確認沒有殘留的 `acp_shim`／CLI／CLI 子行程,(c) 排程沒有被自動重試。
