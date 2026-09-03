## Context

`src/agents/acp.rs` 的 `AcpAgent::start()` 目前完全沒有 timeout：等待初始化握手完成的 `ready_rx.await`、以及每次 `Command::Prompt` 送出後等待 `block_task().await` 回應，兩處都會無限期等待。背後的第三方 crate `agent-client-protocol`（`ChildGuard`）在 Unix 上用 process-group kill 能連坐清掉整棵 process tree，但 Windows fallback 只是單純 `Child::kill()`，只殺得到最外層 process；若 CLI 是透過 `.cmd` wrapper（`cmd.exe` 中介）或 CLI 自己又衍生子行程，底層真正的行程不會被清掉。

2026-09-02～09-03 連續發生兩起卡死事故（cursor-agent 卡 8 小時無偵測、kiro-cli 逾時後底層 process 殘留),都需要人工用 `taskkill` 排查、且一度誤殺到正在服務中的其他 ACP session。已確認不 fork 或送 PR 給 `agent-client-protocol`（見 proposal Non-Goals）。

## Goals / Non-Goals

**Goals:**

- ACP agent 呼叫的任何階段（初始化握手、單次 prompt 執行）都有明確 timeout,不會無限期卡住。
- 逾時後,Windows 上能可靠終止整棵 process tree（含 `.cmd` 產生的 `cmd.exe` 層與 CLI 自己衍生的子行程),不需要人工介入。
- 逾時走現有排程失敗回報路徑,訊息內容明確描述「逾時」而非模糊的執行失敗。

**Non-Goals:**

- 不 fork 或修改 `agent-client-protocol` crate,也不對其送 PR。
- 不實作自動重試。
- 不處理 Unix 平台的 process-tree 清理（既有 process-group kill 已足夠)。

## Decisions

### 用 Windows Job Object wrapper 取代直接呼叫 CLI

新增一個 workspace bin target（`acp_shim`），只在 `#[cfg(windows)]` 路徑使用。行為：

1. 啟動時建立一個具名 Job Object,設定 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`。
2. 把自己（`GetCurrentProcess()`）加入這個 Job。
3. 用 `Stdio::inherit()` 把 stdin/stdout/stderr 原樣轉給真正要跑的 CLI（wrapper 自己的 stdio 是從 `agent-client-protocol` crate 那邊 piped 過來的 handle,inherit 讓真正 CLI 直接讀寫同一組 handle,ACP protocol 的位元組流不受影響)。
4. spawn 真正 CLI,`wait()`,以相同 exit code 結束。

Windows 上,任一 process 建立 Job 並加入自己後,**之後它 spawn 出的所有子孫 process 會自動被納入同一個 Job**（遞迴生效,不管中間隔幾層）。當 wrapper process 被 `Child::kill()` 終止時,系統會自動關閉它持有的所有 handle,包含 Job handle；因為設了 `KILL_ON_JOB_CLOSE`,「最後一個 Job handle 被關閉」會觸發系統把 Job 內所有 process 一起終止——不需要 telebrain 另外呼叫 `TerminateJobObject`,也不需要取得任何 pid。

`acp.rs` 建構 `full_command` 時,Windows 分支改成：`full_command = [acp_shim 執行檔路徑, resolve_command(&self.command), ...原本的 spawn_args]`，其餘（`AcpAgent::from_args` 的呼叫方式、`resolve_command` 本身)不變。非 Windows 平台維持原本直接呼叫,不受影響。

**考慮過的替代方案：**
- Fork `agent-client-protocol` 修 Windows 的 `ChildGuard::terminate()`——使用者已明確排除（維運成本、crate 升級要手動 merge）。
- 逾時後用 command-line pattern 掃描 process 並比對補殺——已在事故排查中實際使用過,證實脆弱且有誤殺風險（曾誤殺正在服務中的其他 session）,只適合當已無其他手段時的最後手段,不適合寫進常態邏輯。

### 兩段式 timeout：60 秒握手 / 10 分鐘單次執行

- 初始化握手（等待 `ready_rx`）：**60 秒**。歷史正常案例是個位數秒完成,60 秒已遠超正常值,足以吸收網路抖動或 CLI 冷啟動,又不會拖太久才發現卡住。
- 單次 prompt 執行（`Command::Prompt` 等待回應）：**10 分鐘**。歷史正常案例約 1-2 分鐘完成（含要爬多個來源的排程),10 分鐘留了足夠餘裕,避免誤殺仍在正常執行中的長任務。

兩者都用 `tokio::time::timeout` 包裝對應的 `.await`。逾時分支要能讓底層 process 被清掉,因此背景 `tokio::spawn` 出來的 task（目前沒有保留 `JoinHandle`）要改成保留 handle,逾時時 `abort()` 該 task 並釋放/drop 掉 `AcpAgent`/`connection`,讓 `ChildGuard` 的 Drop 觸發、殺掉 wrapper、連坐清掉整棵樹。

### 逾時視為 `AgentError::Timeout`,不自動重試

`AgentError` 新增一個 variant 代表逾時（需帶上是哪個階段逾時、逾時秒數,供訊息組字串用)。排程執行路徑（`scheduler.rs` 的 `execute_now`/`fire`）對這個 variant 不做特殊分支,沿用既有 `report_failure` 呼叫,失敗訊息文字經由這個 variant 的 Display 呈現「逾時」而非泛用的執行失敗字樣。

`schedule_execute` MCP tool（`mcp/tools.rs`）在收到 `AgentError::Timeout` 時,回傳的字串要明確包含：已逾時秒數、已終止並清理底層 process 的字樣——取代目前呼叫端（互動中的 agent)自己臆測「系統可能比較忙碌」的情況。

逾時後不觸發任何自動重試,流程視為一次失敗結束,交由下次排程週期的 cron 觸發或使用者手動呼叫 `schedule_execute` 重試。

## Implementation Contract

**行為（observable behavior）：**

- 任何 ACP agent 呼叫（排程自動觸發、`schedule_execute` 手動觸發、互動聊天的 session 開啟）在初始化握手超過 60 秒無回應,或單次 prompt 執行超過 10 分鐘無回應時,該次呼叫以逾時失敗結束,並且 Windows 上啟動的整棵 process tree（wrapper、`cmd.exe` 中介層、真正 CLI 執行檔、CLI 自己衍生的子行程)在逾時後幾秒內全部終止,不留任何殘留 process。
- 排程（`fire`/`execute_now`）遇到逾時時,呼叫既有的失敗回報路徑,對外行為與其他執行失敗一致（不改變 `next_run`/`status` 的既有規則）。
- `schedule_execute` 手動觸發逾時時,回傳的字串包含逾時秒數與「已終止並清理」的明確描述,不是泛用錯誤字樣。

**介面 / 資料形狀：**

- 新增一個 Windows-only 的可執行檔目標,職責是「建立 kill-on-close 的 Job Object、加入自己、透通轉發 stdio、spawn 目標指令」。它的命令列輸入是「真正要執行的指令與其原始參數」,輸出行為是把自己的 exit code 設成與被包裝的目標指令一致。
- `AgentError` 新增一個代表逾時的變體,攜帶「哪個階段逾時」與「逾時秒數」兩項資訊,用於組成使用者看得懂的中文錯誤訊息。

**失敗模式：**

- 逾時 → `AgentError` 的逾時變體 → 排程層 `report_failure`（自動觸發)或 `schedule_execute` 回傳字串（手動觸發),兩條路徑都要能反映「逾時」而非「一般錯誤」。
- 逾時後清理 process tree 失敗（極端情況,例如 wrapper 本身也卡死沒有回應 kill 訊號）不在本次範圍內特別處理,沿用作業系統對 `TerminateProcess` 的既有保證。

**驗收標準：**

- 對一個模擬「初始化握手卡住不回應」的假 ACP agent（測試用假指令,例如永遠不輸出 initialize 回應的腳本),`start()` 應在約 60 秒內回傳逾時錯誤。
- 對一個模擬「握手成功但 prompt 卡住不回應」的假 ACP agent,單次 prompt 呼叫應在約 10 分鐘內回傳逾時錯誤（測試中可用可注入的更短 timeout 常數驗證邏輯路徑,避免真跑 10 分鐘)。
- Windows 上,逾時後可用 process 列舉確認「wrapper 及其建立的所有子孫 process」都已不存在。
- `schedule_execute` 對一個逾時中的排程呼叫時,回傳字串包含逾時秒數字樣與「已清理」相關描述。
- 逾時不觸發任何額外的排程觸發或重試呼叫。

**範圍界線：**

- 範圍內：`acp.rs` 的 timeout 包裝與逾時後清理邏輯、新增的 Windows wrapper 執行檔、`AgentError` 新變體、`scheduler.rs`／`mcp/tools.rs` 對應的錯誤訊息呈現。
- 範圍外：cron 排程觸發時機計算、排程重試/退避策略、Unix 平台的 process 清理邏輯、`agent-client-protocol` crate 本身的任何修改。

## Risks / Trade-offs

- [多一層 wrapper process,理論上增加些微 spawn 延遲與一個額外行程的資源開銷] → 影響極小（多一個轉發 stdio 的輕量行程),相較於卡死事故的代價可接受。
- [Job Object 巢狀語意在極舊 Windows 版本上可能有限制] → telebrain 目前只在使用者本機 Windows 10/11 執行,不考慮舊版相容性。
- [背景 `tokio::spawn` task 需要保留 `JoinHandle` 並在逾時時 `abort()`——如果 abort 時機處理不當,可能與正常完成路徑的 race] → 需要在測試中涵蓋「逾時當下剛好正常完成」的邊界情況,確保不會 double-report 或 panic。
- [60 秒／10 分鐘是依歷史觀察值訂的經驗值,不是理論上限] → 上線後持續觀察 log,若誤殺正常執行中的呼叫,回頭再調整這兩個數字。
