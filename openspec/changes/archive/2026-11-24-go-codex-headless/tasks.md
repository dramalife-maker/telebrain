## 1. codex 後端

- [x] 1.1 新增 `services/agent/codex/` 並落實設計決策「每個回合啟動一次 exec 行程」與「prompt 放最後一個 argv 並關閉 stdin」及需求 Each codex turn runs as one exec process：每次 `Prompt` 啟動一個 `codex exec --json` 行程，新 session 帶 `-C`、續接時用 `exec resume <thread id>` 且不帶 `-C` 並以行程工作目錄代替，固定旗標、model 與 effort 旗標、prompt 為最後一個 argv、stdin 立即關閉、不經 shell；同時新增測試用的假 `codex` 可執行檔（測試二進位自我重新執行，依環境變數輸出指定 JSONL 並記錄收到的參數與環境）；驗證：後端測試涵蓋規格 Each codex turn runs as one exec process 的三個 scenario（首回合指令列、續接指令列、含引號換行百分號反斜線的 prompt 原樣成為單一參數）。
- [x] 1.2 [after: 1.1] 落實設計決策「JSONL 事件轉換規則」與需求 Codex events become agent events、需求 Codex failures are reported to the caller：`agent_message` 完成事件整段轉文字事件且同回合第二段起前置空行、`reasoning` 轉思考事件、四種工具 item 首次出現時送工具事件、`turn.completed` 回 `end_turn`、未知事件與 item 忽略、`turn.failed` 與無 `turn.completed` 的結束回錯誤（訊息優先序為 codex 錯誤訊息、標準錯誤去除 stdin 提示、固定文字 `codex stream ended without turn.completed`）、非致命 `error` item 不中斷；驗證：事件轉換與失敗測試涵蓋兩個需求的所有 scenario（訊息與工具序列、未知事件被忽略、`turn.failed`、無完成事件的結束、非致命 item 錯誤）。
- [x] 1.3 [after: 1.2] 落實設計決策「MCP 以 -c 覆寫注入且 token 只放環境變數」與需求 The telebrain MCP server is injected per run：每個 `MCPServers` 項目產生 `-c mcp_servers.<名稱>.url` 與 `-c mcp_servers.<名稱>.bearer_token_env_var`，token 只放在子行程環境變數且不出現在命令列與日誌，沒有伺服器時不傳 `mcp_servers` 參數；驗證：測試以假 codex 記錄的參數與環境斷言網址與環境變數名稱存在、token 字串不在任何參數中、無伺服器時沒有 `mcp_servers` 參數。
- [x] 1.4 [after: 1.3] 落實設計決策「一律 bypass 且不諮詢權限閘門」、「取消用行程樹終止並保留 thread id」與需求 Codex runs without permission gating、需求 Cancelling a codex turn ends the process tree and keeps the thread：每次傳 bypass 旗標、不呼叫 `OpenOptions.Gate`、`Mode` 不影響；`Prompt` 的 context 取消時以 `go-agent-registry` 的行程樹終止函式結束 codex 與其子行程、回傳 context 錯誤而非串流中斷、保留 thread id；驗證：測試以「拒絕一切的閘門」確認閘門從未被呼叫且每條命令列都有 bypass 旗標；以會啟動子行程並卡住的假 codex 確認取消後兩者都結束、`Prompt` 回 context 錯誤、`ID()` 仍是 thread id。

## 2. session id 與大腦

- [x] 2.1 [after: 1.4] 落實設計決策「以 thread.started 取得 session id 並延後寫入紀錄」與需求 The codex thread id becomes the session id with the first turn：codex session 在第一回合前 `ID()` 為空、`thread.started` 之後為 thread id 且後續 `Prompt` 用 `exec resume`；`UpsertSession` 命令允許空 session id（聊天 id 與 agent 仍必填）；大腦在 `introduce` 與每次 `runPrompt` 結束後若 `ID()` 與已寫紀錄不同就重新寫入，紀錄的 session id 為空時不呼叫 `Resume` 而直接 `Open`；驗證：codex 後端測試（第二個 prompt 用 `exec resume T1` 且 `ID()` 為 `T1`）、`application/session` 測試（空 id 可寫入）、`services/brain` 測試（首回合後紀錄為 `T1`；空 id 紀錄只呼叫 `Open`）。

## 3. 註冊

- [x] 3.1 [after: 1.4] 在註冊表登記 `codex` 並落實需求 Codex is a registered agent profile：`codex` 的 profile 解析為 codex 後端並帶該 agent 的 model 與 effort，指令為空時為 `codex` 且無額外參數；驗證：`services/agent` 的 resolver 測試解析 profile 為 `codex`、model 為 `gpt-5` 的 agent 得到 codex 後端與指令 `codex`，且 `make wire` 通過。

## 4. 收尾驗證

- [x] 4.1 [after: 2.1, 3.1] 更新 `AGENTS.md`（codex 走 headless、權限全開的取捨、session id 延後取得、已知限制含超長 prompt）並完整驗證；驗證：`make test`、`make linter`、`make wire` 全過；Go 契約測試連跑兩次全綠且 `contract-tests/` 無修改；agent 內容 review 後回報。

## 5. 擁有者驗收

- [ ] 5.1 [after: 4.1] 擁有者用真實 codex 做冒煙：把 codex 設為大腦，完成一輪對話、再送一則確認續接同一個 thread、要求呼叫一次 telebrain MCP 工具、取消一次進行中的回合後再送一則；驗證：每步都有回覆、MCP 工具被呼叫且伺服器日誌沒有 token、取消後沒有殘留的 codex 行程，並記錄每則訊息的啟動延遲與工具中途終止後續接是否正常。
