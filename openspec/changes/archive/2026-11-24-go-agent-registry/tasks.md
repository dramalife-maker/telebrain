## 1. ACP 套件與 Profile 介面

- [x] 1.1 落實設計決策「ACP 後端與 Profile 搬進 acp 套件」：把 `Backend`、連線、`Profile` 與 claude-code 的 Profile 移到 `services/agent/acp/`，`services/agent` 暫時保留 `Resolver` 與 `ProfileFor`，行為完全不變；驗證：搬移前後 `go test ./services/agent/...` 與 `go test ./services/brain/...` 的既有測試全數通過，且沒有新增或刪除斷言。
- [x] 1.2 [after: 1.1] 落實設計決策「Profile 擴成行為方法並以小 RPC 介面對 agent 說話」與需求 ACP profiles supply the agent specific session behavior 的 claude-code 與握手部分：`Profile` 介面改為 `SpawnArgs`、`Authenticate`、`ApplyMode`、`Resume`、`ApplyModelEffort`，後端握手固定順序為 initialize、`Authenticate`、開新或 `Resume`、`ApplyMode`、`ApplyModelEffort` 且不引用 profile 名稱，claude-code Profile 行為與現在相同；驗證：新增的假 RPC 測試涵蓋 claude-code 的 `session/set_mode` mode id、`session/resume`、config option 設定 model 與 effort、無 authenticate，以及以記錄呼叫的假 Profile 驗證握手順序；既有 `Test_Backend_*` 測試維持通過。

## 2. 各 agent 的 Profile

- [x] 2.1 [after: 1.2] 落實設計決策「每個 agent 一個檔案」的 cursor 部分與需求 ACP profiles supply the agent specific session behavior 的 cursor 情境：新增 `services/agent/acp/cursor.go`，bypass 時啟動參數 `--force` 置前且不重複、連線後送 `authenticate` 方法 id `cursor_login`、mode id 為 `agent`、resume 用 `session/load`、model 與 effort 用 config option；驗證：以假 RPC 的表格測試涵蓋 `["acp"]` 在 bypass 與 auto 下的參數、base 已含 `--force` 不重複、authenticate 的方法 id、`session/load` 的呼叫與 mode id。
- [x] 2.2 [after: 1.2] 落實設計決策「每個 agent 一個檔案」的 agy 部分與需求 ACP profiles supply the agent specific session behavior 的 agy 情境：新增 `services/agent/acp/agy.go`，bypass 時附加 `--dangerously-skip-permissions` 且不重複、mode id 為 `agent`、resume 用 `session/load`、model 與 effort 用 config option、沒有 authenticate；驗證：以假 RPC 的表格測試涵蓋參數在 bypass 與 auto 下的結果、已含旗標不重複、`session/load` 與 mode id、config option 呼叫。

## 3. 註冊表與預設

- [x] 3.1 [after: 2.1, 2.2] 新增 `services/agent/registry.go` 並改寫 `Resolver`，落實設計決策「註冊表登記後端建構函式而非 init 自註冊」與「預設指令與參數只留 domain/settings 的 ProfileDefaults」，以及需求 Agent backends are resolved through a registry、需求 Profile defaults have a single source、需求 Unregistered profiles are a configuration error, not a crash：註冊表明列 claude-code、cursor、agy，`Resolver` 只靠註冊表建立後端並在指令或參數為空時使用 `settingsdomain.ProfileDefaults`；`ProfileDefaults` 的 agy 改為 `agy` 加 `["acp"]`；移除 `ProfileFor` 與各 Profile 的預設方法；`cmd/server` 的組裝改用新 `Resolver`；驗證：`services/agent` 測試涵蓋三個 profile 解析成功並帶 model 與 effort、codex 與 kiro 回含 profile 名稱的「尚未支援」錯誤且未啟動行程、cursor 空設定使用 `agent` 加 `acp`、`database/repository` 的存預設測試顯示 agy 存成 `agy` 與 `["acp"]`，並且 `make wire` 通過。

## 4. 行程終止

- [x] 4.1 [after: 1.2] 落實設計決策「以行程群組啟動並終止整棵行程樹」與需求 Agent processes are started and terminated as a tree：Windows 以 `CREATE_NEW_PROCESS_GROUP | CREATE_NO_WINDOW` 啟動並以 `taskkill /F /T /PID` 終止、非 Windows 設 `Setpgid` 並對群組送 `SIGKILL`，`Close` 寬限逾時與握手失敗的 `kill` 都走同一個終止函式，找不到行程的錯誤被忽略；驗證：`services/agent/acp` 測試用假 agent 啟動子行程，斷言 `kill` 之後與 `Close` 寬限逾時之後主行程與子行程都已結束（Windows 與其他平台以條件編譯各自成立）。

## 5. 收尾驗證

- [x] 5.1 [after: 3.1, 4.1] 更新 `AGENTS.md` 的 agent 說明（註冊表、一檔一 agent、agy 預設、codex 與 kiro 狀態）並完整驗證；驗證：`make test`、`make linter`、`make wire` 全過；Go 契約測試連跑兩次全綠且 `contract-tests/` 無修改；agent 內容 review 後回報。

## 6. 擁有者驗收

- [ ] 6.1 [after: 5.1] 擁有者對本機的真實 CLI 做冒煙：分別把 cursor 與 agy 設為大腦，各送一則訊息並要求呼叫一個 telebrain MCP 工具；驗證：兩者都能回覆、MCP 工具有被呼叫、結束後工作管理員沒有殘留的 agent 子行程；並記錄 cursor 是否需要 workspace trust 才能在新目錄工作。
