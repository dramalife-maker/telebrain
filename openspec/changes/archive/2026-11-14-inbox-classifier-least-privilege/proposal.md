## Problem

收件匣分類器（`src/inbox/classifier.rs` 的 `AcpRequestClassifier`）以 `SessionMode::Bypass` 開 session，工作目錄為 `classifier_cwd`（設定的 brain 工作目錄）。Bypass 會略過所有權限詢問，`DenyAllPermissions` 永遠不會被呼叫。分類器的輸入是白名單聊天中他人傳來的訊息原文，訊息內容若誘導 agent 使用工具，agent 可在該目錄執行指令或修改檔案。

## Root Cause

`session-mode-auto-bypass` 把分類器歸為與排程、followup 相同的無人值守路徑而設為 `Bypass`；但分類只需要產生文字，不需要任何工具。建議分析（`src/inbox/advice_agent.rs`）已採用 `default` 模式、暫存目錄與拒絕權限，分類器沒有跟進。

## Proposed Solution

- 分類器改用 `SessionMode::Auto`，權限詢問送到 `DenyAllPermissions` 並被拒絕。
- 分類器的工作目錄改為每次分類新建、結束後刪除的空暫存資料夾，與 `schedule-nl-create` 的 drafter 共用同一個建立／清除工具（抽到 `src/agents/scratch_dir.rs`）。
- 規格中的 call-site 預設表更新：Inbox classifier 與 Schedule drafter 為 `Auto`＋空暫存目錄。

## Non-Goals (optional)

- 不改排程 agent 與 followup 的 `Bypass`（它們需要工具執行使用者交辦的工作）。
- 不改建議分析 session（已是受限設定）。
- 不改分類 prompt 或判定邏輯。
- 不移除 `classifier_cwd` 設定欄位（改為不再用於分類 session）。

## Success Criteria

- `AcpRequestClassifier` 開 session 時 `mode` 為 `Auto`、`cwd` 為空暫存資料夾，分類結束（含錯誤路徑）後該資料夾不存在；以單元測試驗證。
- drafter 改用共用工具後，`schedule-nl-create` 的測試不改期望值且通過。
- `cargo test`、`cargo clippy --all-targets`、`cargo fmt --check` 通過。

## Impact

- Affected specs: `acp-session-mode`
- Affected code:
  - Modified: src/inbox/classifier.rs
  - Modified: src/schedule_draft.rs（改用共用暫存目錄工具）
  - New: src/agents/scratch_dir.rs
  - Modified: src/agents/mod.rs
- 前置：須在 `schedule-nl-create` 封存後實作。
