<!--
TDD: each behavior ships as failing test first, then implementation to green.
-->

## 1. Store：scoped update

- [x] 1.1 先寫失敗測試：scoped store update（對齊 design「Scoped store update 對齊 remove_memory」）在 `exact_scope_only=true` 時只改自己的 thread-scoped 列、拒絕全域／他 thread／未知 id，並套用 Empty／TooLong；驗證：新增 `userdata` 測試（例如 `memory_update_scoped_*`）先紅
- [x] 1.2 實作 viewer-scoped update API，滿足 Requirement「Memory content can be updated in place」的 content／scope 不變契約，並支援 MCP／slash 的可見性差異；驗證：1.1 測試轉綠，既有無 scope `update_memory` 桌面測試仍過

## 2. MCP `memory_update`

- [x] 2.1 先寫失敗測試：`memory_update` 成功改自己的列、不能改全域／他 thread、空／過長拒絕（Requirement: Brain can manage memories via MCP tools）；驗證：`src/mcp/tools.rs` 測試先紅
- [x] 2.2 實作 `memory_update` tool、加入 tool 清單與 allowlist／permission titles，briefing 提到 `memory_update`；驗證：2.1 與既有 `permission_titles` 測試轉綠，`cargo test` 相關模組通過

## 3. Slash `/remember update`

- [x] 3.1 先寫失敗測試：`take_remember` 辨識 `update <id> <text>`，usage 錯誤不改表（Requirement: User can manage memories via /remember）；驗證：`src/commands.rs` 測試先紅
- [x] 3.2 實作 slash update 路徑（可見範圍含全域，對齊 design「MCP 與 slash 的權限不對稱保留」），更新 USAGE／help；驗證：3.1 與 main 命令整合路徑測試／手動斷言轉綠

## 4. Update notify 與文件

- [x] 4.1 先寫失敗測試：成功 update 後 live main-chat 收到靜默通知、topic 不收（Requirement: Successful update notifies a live main-chat session when present；design「更新成功後通知 live main-chat」）；驗證：brain／mcp notify 測試先紅後綠
- [x] 4.2 更新 README（或同等操作說明）提到 `memory_update` 與 `/remember update`，並確認 size-limit 行為含 update（Requirement: Memory writes enforce size limits）；行為落在既有 `explicit-long-term-memory` delta（design「不另開 capability spec」）；驗證：文件內容審查 + `cargo test` 全綠
