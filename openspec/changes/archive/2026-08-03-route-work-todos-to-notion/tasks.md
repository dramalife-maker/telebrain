## 1. 設定管理：config 新增可選的 notion-reporter 區塊

- [x] 1.1 在 `config.example.yaml` 新增可選的 `notion_reporter.url`／`notion_reporter.token` 範例區塊，並在設定載入程式碼中新增對應欄位（未設定時保持為 `None`）。驗證方式：只提供其中一個欄位或都不提供時啟動 telebrain，確認程式不拋出設定錯誤，符合「notion-reporter integration is optional and configuration-gated」的行為。
- [x] 1.2 實作「當 `notion_reporter.url` 與 `notion_reporter.token` 皆存在時才視為已啟用」的判斷邏輯，作為後續掛載 MCP server 與白名單設定的依據。驗證方式：撰寫單元測試涵蓋「兩者皆有」「僅有一個」「兩者皆無」三種情況，斷言啟用旗標的結果。

## 2. 掛載方式：沿用既有多 McpServerRef 機制

- [x] 2.1 在 `brain.py` 建立第二個 `McpServerRef`（name 固定為 `notion-reporter`），並在 notion-reporter 已啟用時將其與現有 `self._mcp` 一併傳入 `open_session`/`resume_session` 的 `mcp_servers` 參數，不修改 `acp.py` 的既有機制。驗證方式：手動或整合測試觀察 ACP session 建立時傳入的 `mcp_servers` 陣列，在已啟用情境下長度為 2、未啟用情境下長度為 1。

## 3. 白名單範圍：僅開放 create_task 與唯讀查詢工具

- [x] 3.1 在 `_ALLOWED_TITLES` 中新增 `notion-reporter` 的 `create_task`、`query_tasks`、`query_tasks_by_status`、`get_status_options`、`list_projects` 五個工具名稱，且僅在 notion-reporter 已啟用時生效，落實「Whitelisted notion-reporter tools」需求。驗證方式：單元測試分別在啟用/未啟用情境下檢查 `_ALLOWED_TITLES`（或等效的白名單集合）是否包含/不包含這些名稱。
- [x] 3.2 確認 `_gate` 機制會擋下白名單外的 notion-reporter 工具呼叫（如 `update_task`），行為與現有 telebrain 工具白名單一致。驗證方式：撰寫測試模擬大腦嘗試呼叫 `update_task`，斷言呼叫被 `_gate` 阻擋。

## 4. 分流判斷準則寫入 `_briefing()`

- [x] 4.1 更新 `_briefing()` 文案，加入「工作/公司事務（公司、專案、同事、會議、部署、客戶等情境）呼叫 notion-reporter 的 create_task；個人提醒呼叫既有 todo_add；無法判斷時應詢問使用者」的具體準則，落實「Work items are routed to notion-reporter」「Personal reminders are routed to the local todo tool」「Ambiguous classification is resolved by asking the user」三項需求，且僅在 notion-reporter 已啟用時加入相關文案。驗證方式：人工檢視 `_briefing()` 輸出文字，確認未啟用時不出現 notion-reporter 相關描述。
- [x] 4.2 手動對話驗證分流行為：輸入一則明確工作性質訊息（例如「明天要跟客戶開會，幫我記一下」），確認大腦呼叫 `create_task` 而非 `todo_add`；輸入一則明確個人提醒（例如「幫我記一下要買牛奶」），確認大腦呼叫 `todo_add` 而非 `create_task`；輸入一則語意模糊的訊息，確認大腦先詢問使用者而非直接寫入任一系統。驗證方式：對照三個情境的實際 MCP 呼叫紀錄（log 或測試環境的 tool call 紀錄）。

## 5. 憑證解析：Claude Code user MCP 為主、專案 config 可選覆寫

- [x] 5.1 實作 `resolve_notion_reporter_ref`（或等效）：在無專案覆寫時，從 Claude JSON 頂層 `mcpServers["notion-reporter"]` 解析 HTTP／`streamable-http` 的 `url` 與 `headers.Authorization` Bearer token；路徑候選含 `CLAUDE_CONFIG_DIR` 與 `~/.claude.json`（見 design）。檔案缺失、非法 JSON、型別不符或缺 Authorization 時回傳 `None` 且不阻擋啟動。驗證方式：單元測試以暫存假 Claude JSON／注入路徑涵蓋成功解析、缺 server、stdio 型別、缺 Authorization、損壞 JSON。
- [x] 5.2 接上啟動接線：解析順序為專案 `notion_reporter`（完整時優先）→ Claude Code user MCP → `None`；將結果作為 Brain 的 `notion_mcp`，落實「notion-reporter credentials resolve from Claude Code user MCP with optional project override」。驗證方式：單元測試斷言「僅 Claude JSON」「僅專案覆寫」「兩者皆有則用專案 URL」「兩者皆無」四種情況的回傳 `McpServerRef`（或 `None`）與 url／token。
- [x] 5.3 更新 `config.example.yaml` 註解：標明預設讀取 Claude Code user scope `notion-reporter`，專案區塊為可選覆寫、可不填。驗證方式：內容審查確認註解含 Claude Code／user MCP／覆寫語意，且範例仍為註解狀態。
