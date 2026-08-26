## 1. AgentEvent 與 ACP 翻譯

- [x] 1.1 以失敗測試鎖定 `AgentEvent` 擴充 thought 變體，以及 `translate_update` 對 `AgentThoughtChunk` 回傳該變體（對應 design「AgentEvent 擴充 thought，ToolEvent 只當活動訊號」）。驗證：`cargo test` 相關測試名稱含 thought／AgentThoughtChunk 且先失敗。
- [x] 1.2 實作 thought 變體與 `translate_update` 映射，使 thought 不再被丟棄；`ToolEvent` 仍可作為活動訊號。驗證：1.1 的測試改為通過；`cargo test -p telebrain`（或專案慣用 crate 測試指令）通過相關模組。

## 2. 佔位狀態機（TDD）

- [x] 2.1 以單元測試描述粗粒度相位：initial `…`、thought→`思考中…`、tool→`執行工具中…`（不含水具名）、15s→`仍在處理…`、300s→maybe-stuck 文案、活動後回到活動相位、相同文案不 edit、2s 節流（對應 design「粗粒度文案與固定門檻」「長靜默只提示不取消」與 requirements「Placeholder shows coarse live status during chat-triggered turns」「Idle timers escalate status without cancelling the turn」「Status edits are throttled」）。驗證：測試先失敗；斷言 maybe-stuck 路徑不呼叫 cancel。
- [x] 2.2 實作狀態機／編輯器（可為 `src/placeholder_status.rs` 或同等模組），掛在佔位訊息擁有者並由 EventSink 驅動（對應 design「狀態機掛在佔位訊息擁有者，由 EventSink 驅動」）：`on_event`、無活動監視、回合結束停止心跳。驗證：2.1 測試通過。
- [x] 2.3 以測試鎖定 bypass 開時狀態文案帶可見前綴（對應 design「bypass 前綴」與 requirement「Bypass state is visible during and after each run」）。驗證：測試涵蓋至少一個 live-status 相位字串以 bypass marker 開頭。
- [x] 2.4 實作 bypass 前綴注入於每次狀態渲染。驗證：2.3 測試通過。

## 3. 接入 chat 觸發輪次

- [x] 3.1 將狀態編輯器接入 `Brain::run_prompt`（及任何同等 chat 觸發佔位路徑，含 `/task` topic 執行）：送佔位後啟動監視，prompt 期間依事件更新，結束前停止監視再最終 edit；狀態 edit 失敗只 warn 不中斷。驗證：既有 brain／task 相關測試仍過；必要時補一個 mock ChatAdapter 測試確認狀態 edit 與最終 edit 使用同一 message id。
- [x] 3.2 確認排程路徑不新增使用者可見佔位狀態（Non-Goal）。驗證：閱讀／測試排程執行路徑無新的 live-status placeholder send；`cargo test` 排程相關測試通過。

## 4. 收斂驗證

- [x] 4.1 跑完整相關測試與 `spectra validate placeholder-live-status`（若 apply 流程需要）。驗證：`cargo test` 通過；specs 中四個 requirement 名稱皆可在 tasks／實作對應點對上。
