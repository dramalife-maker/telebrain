## Context

- 大腦日常 session 以 `SessionMode::Auto` 開啟，工作目錄為空資料夾，只掛 telebrain MCP。系統提示（`brain.rs` briefing）寫明不讀檔、不改檔、不跑指令。
- 權限檢查：主場 session 用 `GlobalGate`（`src/brain.rs`）——白名單 MCP title 放行；`kind == "other"` 但不在白名單則拒絕；其他 kind（read／edit／execute 等）一律放行。指定專案時用 `ProjectGate`（`decide()`）。
- 建議討論輪次：`Brain::handle` 透過 `resolve_advice_note` 取得 `advice_id`（`inbox-advice-thread-api`），並以 `run_prompt(..., advice_id, reply_to)` 執行。
- `PermissionAsk { kind, title, command, raw }`：`raw` 為 ACP `request_permission` 的原始欄位，路徑欄位名稱依 agent 而異。
- 已啟用專案：`projects` 表（`enabled`、`path`），`project_list` MCP 工具亦會列出。

## Goals / Non-Goals

**Goals:**

- 建議討論輪次中，大腦能讀已啟用專案、不能改、不能讀專案以外。

**Non-Goals:**

- 一般對話權限、交辦工具、介面。

## Decisions

### 先確認各 agent 何時會詢問權限

大腦可能是 claude-code、kiro、cursor 任一 profile。部分 agent 在 Auto 模式下讀檔不會發出權限詢問（例如 claude-code 的 `acceptEdits` 自動放行讀取）。實作第一步以 spike 確認：在建議討論輪次中，各 profile 的讀檔、搜尋、寫檔、執行是否會進到 `PermissionGate::on_permission`，以及 `raw` 中路徑欄位的名稱；結果寫成 `src/brain.rs` 中路徑擷取函式的對照註解與測試資料。若某 profile 的讀取不會詢問權限，該 profile 以其 spawn 參數或 session mode 設定讓讀取必須詢問（例如 claude-code 用不自動放行讀取的模式）；若無法做到，該 profile 在建議討論輪次不開放讀檔、維持既有提示，並在 log 記錄一次。

### 建議討論輪次旗標

`Brain` 持有 `advice_turns`（以 session key 索引的 `AdviceTurnScope { advice_id, projects }`），gate 在 session 建立前即可查詢；`run_prompt` 在 `advice_id` 有值時於送出 prompt 前登記，以 guard 在結束後（含錯誤、逾時與取消）清除。只有 claude-code profile 且 session 未綁專案時登記。`project_roots` 取自當下 `enabled = 1` 的專案路徑（正規化為絕對路徑）。

### 權限檢查

`GlobalGate` 取得 slot 的 `advice_turn`：

- 有 `advice_turn` 時：白名單 MCP 照舊放行；`kind` 為讀取類（read、search、fetch 以外的本機列檔，依 spike 對照）且所有路徑經正規化後皆位於某個 `project_roots` 之下 → 放行；其他（寫、改、刪、執行、`other` 非白名單、路徑在外、無法判定路徑）→ 拒絕並寫稽核 `[大腦越權被拒] advice#<id> <kind> <路徑或指令>`。
- 沒有 `advice_turn` 時：行為與現在完全相同。

路徑比較：正規化（解析 `..`、統一分隔符號與大小寫於 Windows）後以路徑前綴判斷，`C:\proj\a` 不得匹配 `C:\proj\abc`。

### Prompt 附註

建議討論輪次的 prompt（`resolve_advice_note` 產生的附註）加上：`這一輪你可以讀取以下專案資料夾（只能讀，不能修改、不能執行指令）：` 加上 `- <名稱>：<路徑>` 清單；沒有已啟用專案時改為 `目前沒有可讀取的專案。`。

## Implementation Contract

**Behavior**：建議討論中請大腦查專案，大腦能讀取已啟用專案的檔案並回答；嘗試改檔、執行指令或讀專案外路徑會被拒絕並留下稽核。一般對話不受影響。

**Interface**：無新 API 或 MCP 工具；`SessionSlot.advice_turn`、路徑擷取函式 `ask_paths(&PermissionAsk) -> Option<Vec<PathBuf>>`。

**Failure modes**：路徑無法擷取 → 拒絕；專案路徑不存在 → 該專案不列入 `project_roots`；旗標清除必須在所有結束路徑執行。

**Acceptance criteria**

- `cargo test`：路徑擷取（各 profile 的 raw 範例）、前綴比較（`..`、大小寫、相似前綴）、advice 輪次放行專案內讀取、拒絕寫入／執行／專案外／無法判定路徑並寫稽核、非 advice 輪次行為與現在一致（既有 gate 測試期望不變）、旗標在錯誤與逾時後清除、prompt 附註含專案清單與無專案文字。
- spike 結果記錄於路徑擷取函式旁的註解。
- 不得在正式環境對真實建議發訊息驗證；上線驗證由 PM 執行。

**Scope boundaries**

- In：`src/brain.rs`（旗標、gate、prompt 附註）、必要的 profile 參數調整、測試。
- Out：一般對話權限、MCP 工具、介面、其他 session（scheduler、followup、advice 分析）。

## Risks / Trade-offs

- [建議內容來自他人訊息，可能誘導大腦讀出專案內容並寫進回覆草稿] → 使用者已知悉並選擇此方案；限制為唯讀、限已啟用專案，回覆草稿仍需使用者採用後才會送出。
- [部分 profile 讀檔不經權限詢問] → spike 確認；無法強制時該 profile 不開放。
