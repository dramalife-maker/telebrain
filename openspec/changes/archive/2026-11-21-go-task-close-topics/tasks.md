## 1. forum topic

- [x] 1.1 對照 Rust 版 `src/chat/telegram.rs`，在 Go 的 Telegram 介面補上 forum topic 建立、關閉、刪除，使用相同的 Bot API 方法與參數，供 Requirement「Task command parity」與「Close command parity」使用。驗證：以假 Bot API 的單元測試斷言方法名稱與參數。

- [x] 1.2 落實 Requirement「Project writable gate parity」：對照 Rust 版 `src/permissions.rs`、`src/brain.rs` 的 project gate 與 audit log 寫入，讓所有綁定專案的 session（`/task`、`/project switch`、resume）依 writable 旗標決定權限；codex 後端一律 bypass 的既有取捨不變（在 AGENTS.md 註明 codex 不受此閘門約束）。驗證：table-driven 單元測試涵蓋唯讀／可寫 × read／write／execute × 白名單，唯讀寫入被拒時有 audit log；以假後端確認 `/project switch` 與 resume 後的 session 也套用閘門。

## 2. /close

- [x] 2.1 [after: 1.1] 落實 Requirement「Close command parity」：對照 Rust 版 `src/commands.rs` 的 `/close` 與 `openspec/specs/close-topic-command`。驗證：指令與大腦單元測試；5 個 `Test_Close_*` 對 Go 執行檔通過。

## 3. /task

- [x] 3.1 [after: 1.1] 落實 Requirement「Task command parity」：對照 Rust 版 `/task` 擷取 prompt、退回行為、`--agent` 解析與 `openspec/specs/task-project-routing` 對應 Requirement。驗證：擷取結果解析與 `--agent` 解析的 table-driven 測試；4 個 `Test_Task_*` 與 `Test_SystemPrompt_FreshSessionReceivesLayers`（經 `/task` 開 topic）對 Go 執行檔通過。

## 4. 整體驗證

- [x] 4.1 [after: 1.2, 2.1, 3.1] `make test`、`make linter`、`make wire` 通過；契約測試第一到四批以 Go 執行檔連跑兩次全綠，且 `contract-tests/` 無修改。
