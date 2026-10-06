## Context

`confirm_add`（`src/inbox/confirm.rs`）目前先把紀錄標記 `captured`，再呼叫 `add_todo` closure 寫入內建 mytodo，回傳 `i64` todo 編號；inbox callback handler 在 `src/main.rs` 注入該 closure。`AcpRequestClassifier`（`src/inbox/classifier.rs`）已示範「每次開獨立一次性 Bypass session、用完即關」的模式，但不掛任何 MCP。`McpServerRef`（`src/agents/base.rs`）只有 `name`／`url`／`token`，`mcp_payload`（`src/agents/acp.rs`）一律轉成 HTTP 加 `Authorization: Bearer`。Settings 的機密欄位以 `SECRET_MASK` 遮罩（`src/config.rs`）。

使用者各自使用不同的待辦工具，需要把確認後的 inbox 項目寫到該工具。

## Goals / Non-Goals

**Goals:**

- 確認「加入」時寫入使用者設定的單一全域目的地，預設為 mytodo。
- 目的地可透過 HTTP MCP server 由一次性 agent session 建立項目，並取得不透明 `ref`。
- 寫入失敗時 inbox 紀錄維持未處理、按鈕保留、使用者收到失敗提示。

**Non-Goals:**

- webhook sink、per-chat 目的地覆寫、確認時多目的地選擇。
- stdio command 與 OAuth 型 MCP server（現有 `mcp_payload` 不支援）。
- 失敗時自動退回 mytodo。
- 限制目的地 MCP 內可用的工具種類。

## Decisions

### TodoSink 抽象與 ref 契約

新增 `TodoSink`：輸入 `InboxRecord` 與已組好的內容，成功回傳不透明 `ref: String`，失敗回傳原因字串。實作兩種：`MytodoSink`（呼叫 `UserDataStore::add_todo`，`ref` 為編號字串）與 `McpAgentSink`。`InboxActionResult::Added` 由 `todo_id: i64` 改為 `ref: String`。

替代方案：保留 `i64` 並另開欄位放 URL。否決：Notion 等目的地沒有整數編號，兩個欄位會讓 mytodo 與外部目的地的回饋邏輯分叉。

### 先寫目的地、成功後才標記 captured

`confirm_add` 先檢查紀錄存在且未處理，再呼叫 sink；只有 sink 回傳 `ref` 才把紀錄標記 `captured`。sink 失敗時不改紀錄狀態。

替代方案：維持「先標記、失敗再回滾」。否決：回滾本身可能失敗，且標記期間重複點擊會被判為已處理。

重複點擊防護：同一筆在 sink 執行期間以記憶體內的 in-flight 集合（key 為 `(chat_id, thread_id, message_id)`）擋住第二次點擊，回報「處理中」。

### 防重複靠內容中的 record id 標記

內容模板在既有 `[inbox]` 多行模板上加入一行 `id: <chat_id>:<thread_key>:<message_id>`。mcp-agent 的 prompt 固定要求：先用該 `id` 字串搜尋目的地是否已有項目，已有則回傳既有項目的 `ref`，沒有才建立。

替代方案：telebrain 端直接呼叫 MCP 查詢工具。否決：各 MCP 的查詢介面不同，無法通用。此決策依賴 agent 遵守 prompt，失敗訊息因此一律附註「可能已建立，請先檢查」。

### 每次獨立一次性 session，只掛目的地 MCP

`McpAgentSink` 仿 `AcpRequestClassifier`：經 `resolve_enabled_agent` 取得 backend，開 `SessionMode::Bypass` 的新 session，`mcp_servers` 只含目的地 MCP，prompt 後立即 `close`。Agent profile 沿用目前 brain 的 agent（與 classifier 的 `classifier_agent_name` 相同來源）。權限一律放行。

安全前提：inbox 只收白名單 chat，訊息來源已經操作者認可。白名單放寬或改為接受任意來源時，必須重新評估此決策。

替代方案：只放行屬於目的地 MCP 的工具呼叫、拒絕其餘。否決理由由使用者決定（前提如上），實作較簡單。

### ref 的取得與逾時

prompt 要求 agent 最後輸出單獨一行 `REF: <值>`。sink 取 transcript 最後一個 `REF:` 行；沒有、值為空、整體超過 60 秒（含 session 啟動）或 agent 回報錯誤，一律視為失敗並關閉 session。

### 目的地設定存放與遮罩

設定為全域單列：`todo_destination`（`mytodo` 或 `mcp_agent`）、`mcp_name`、`mcp_url`、`mcp_token`、`instruction`。`mcp_token` 在設定 API 以 `SECRET_MASK` 回傳，儲存時收到 `SECRET_MASK` 則保留舊值，行為與 `mcp.token`、`user_client_api_hash` 一致。目的地為 `mcp_agent` 時，`mcp_url` 與 `mcp_token` 不得為空，否則儲存被拒絕。

`McpServerRef` 沿用現有欄位，無需新增型別；目的地 server 以其 `name`／`url`／`token` 填入。

## Implementation Contract

**行為**

- 目的地為 `mytodo`：按「加入」後行為與現況相同，成功文字為 `已加入待辦 #<編號>`；紀錄成功寫入後標記 `captured`。
- 目的地為 `mcp_agent`：按「加入」後，成功時紀錄標記 `captured`、鍵盤該列換成單一狀態按鈕 `✅ 已加入待辦 <ref>`、toast 為 `已加入待辦 <ref>`；失敗時紀錄狀態不變、鍵盤不變、以 alert 顯示 `處理失敗：<原因>（可能已建立，請先檢查）`。
- sink 執行中同一筆再被點擊：回報 `處理中`（toast），不啟動第二個 session。

**資料形狀**

- 內容模板在 `msg:` 行之後新增 `id: <chat_id>:<thread_key>:<message_id>` 一行，其中 `thread_key` 為 `thread_id` 字串，或 `_` 表示 null。mytodo 內容同樣含此行。
- `InboxActionResult::Added { ref: String }`。

**驗收**

- `confirm_add` 單元測試：sink 失敗時紀錄 `status` 仍為 `None`；sink 成功時為 `captured`。
- `McpAgentSink` 以 fake backend 測試：回傳含 `REF:` 行、缺 `REF:` 行、逾時、agent 錯誤四種情況。
- 設定 API 測試：`mcp_token` 回傳遮罩、遮罩值不覆寫舊 token、`mcp_agent` 缺 url／token 被拒。

**範圍**

- In scope：`TodoSink`、兩個實作、`confirm_add` 順序與簽章、callback 回饋文字、目的地設定與 settings 頁欄位。
- Out of scope：webhook、per-chat 覆寫、stdio／OAuth MCP、自動退回 mytodo、digest 排程與分類邏輯。

## Risks / Trade-offs

- [Bypass session 在被注入的內容下可執行任意工具] → 前提是白名單 chat；白名單放寬時重新評估（見決策）。
- [agent 不遵守先搜尋再建立，重試造成重複] → 失敗訊息附「可能已建立」；id 標記讓使用者能手動辨認。
- [agent 建立成功但未輸出 `REF:`，被判失敗] → 同上，使用者重試前先檢查。
- [一次性 session 冷啟動延遲] → 確認待辦非即時互動，逾時上限 60 秒。
- [HTTP + Bearer 限制排除 OAuth 型 MCP（例如官方託管的 Notion MCP）] → 使用者需提供支援 Bearer 的 MCP server；stdio 與 OAuth 為後續變更。

## Migration Plan

- 新設定欄位預設 `todo_destination = mytodo`，既有部署升級後行為不變。
- 資料庫新增欄位走既有 `schema.sql` 的欄位新增方式，缺欄位時以預設值讀取。
- 回滾：把 `todo_destination` 設回 `mytodo` 即回到現況行為；已寫入外部目的地的項目不受影響。

## Open Questions

- 無。逾時預設 60 秒，若實測不足再調整。
