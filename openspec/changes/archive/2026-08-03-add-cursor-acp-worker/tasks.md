## 1. Profile 機制

- [x] 1.1 Decision: Profile 資料放在 `src/telebrain/agents/profiles.py` — 新增該模組，定義 `claude-code` 與 `cursor` profile（auth_method_id、mode_ids、resume_kind）。完成時：ASK/PLAN 對 Claude 為 `default`/`plan`、對 Cursor 為 `agent`/`plan`；未知名稱可被查表拒絕。驗證：單元測試断言兩 profile 的 mode mapping 與 auth 欄位；覆蓋 requirement「ACP backend applies a named agent profile」。
- [x] 1.2 Decision: AgentConfig 增加顯式 `profile` 欄位（預設 `claude-code`），載入非法值時 fail fast。完成時：舊 config 無需修改即可載入；`profile: nope` 拋出含合法值清單的錯誤。驗證：config 單元測試；覆蓋 scenario「Unknown profile fails fast」。
- [x] 1.3 `_build_backends` 將各 agent 的 `profile` 傳入 `AcpBackend`。完成時：enabled agents 各自帶正確 profile 建構 backend。驗證：針對 `_build_backends` 或整合型單元測試檢查建構參數。

## 2. ACP backend 套用 profile

- [x] 2.1 改造 `AcpBackend._start`：依 profile 在 initialize 後選擇性 `authenticate`、用 profile mode_ids 呼叫 `set_session_mode`、依 resume_kind 走 `resume_session` 或 Cursor `session/load` 等價呼叫。完成時：Claude profile 不呼叫 authenticate 且 mode 仍為 `default`/`plan`；Cursor profile 呼叫 `authenticate(methodId=cursor_login)` 且 ASK→`agent`。驗證：擴充 `tests/test_acp.py` fake conn 斷言呼叫序；覆蓋 requirement「Profile owns auth, resume, and mode mapping」。
- [x] 2.2 Decision: Windows 上 `agent` 命令解析 — 沿用既有 `_resolve_command`（無副檔名補 `.cmd`）；文件允許寫 `agent.exe`。完成時：Windows 上 `_resolve_command("agent")` 回傳 `agent.cmd`。驗證：既有或新增 `_resolve_command` 測試。

## 3. Cursor extension 與權限

- [x] 3.1 Decision: `_AcpClient` 實作 Cursor blocking extension 的安全回應 — 對 `cursor/ask_question`、`cursor/create_plan` 回 skip/reject/cancelled，通知型 extension 可 no-op。完成時：blocking 請求在同一輪得到 JSON-RPC 結果，不會因缺少 handler 而掛起。驗證：單元測試模擬 extension 請求；覆蓋 requirement「Blocking vendor extensions never hang the worker」。
- [x] 3.2 確認 Cursor permission options 仍走 `_pick_option` 的 once 語意且排除 always。完成時：allow/deny 政策只選 once 類 option。驗證：既有 `_pick_option` 測試仍過，必要時補 Cursor 風格 option；覆蓋 requirement「Worker session with Cursor supports prompt and permission asks」。

## 4. 設定範例與文件

- [x] 4.1 Decision: 本階段不 spike MCP；brain 維持 Claude — 更新 `config.example.yaml`：加入註解範例 `cursor` agent（`command: agent`, `args: [acp]`, `profile: cursor`），`brain.agent` 維持 `claude-code`。完成時：讀者可複製範例啟用 worker。驗證：人工檢查 example；覆蓋 requirement「Cursor CLI can be configured as an enabled worker」與「Documentation states Cursor worker prerequisites and limits」。
- [x] 4.2 更新 README：安裝／`agent login` 前置、如何啟用 Cursor worker、本階段不做 brain=Cursor、blocking extension 自動拒絕。驗證：README 段落內容審查。

## 5. 驗證與手動 spike

- [x] 5.1 Decision: 測試策略以單元為主、手動 spike 為輔 — 跑相關自動化測試（至少 `tests/test_acp.py` 與 config 測試）全部通過。驗證：`pytest tests/test_acp.py`（及本次新增測試檔）exit 0。
- [x] 5.2 手動 spike（本機已安裝並登入 Cursor CLI）：在 `config.yaml` 啟用 cursor worker，對已註冊專案 dispatch 一個短任務，確認 topic 有文字輸出且 run 正常結束（非因 extension 無 handler 而 timeout）。驗證：勾選本項並記下 stop_reason；若環境無 Cursor CLI 則註明 blocked 與原因。
