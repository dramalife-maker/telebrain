## 1. TDD 紅燈：DB 與開機快取不一致

- [x] 1.1 新增失敗中的測試：開機 catalog／backends 仍為 kiro，SQLite `agents` 列已改為 cursor 且 model NULL 時，解析／開新 session 路徑必須以 DB 為準（對應 Decision: TDD — 先測「改 DB 後再開 session」再改 production；Requirement: Open or rebuild ACP session reads agent row from SQLite）。驗證：`cargo test` 中該測試名稱失敗且斷言指向 cursor／`agent` 與 model 缺席。
- [x] 1.2 新增失敗中的測試：`enabled = 0` 或列不存在時開 session 必須失敗且不得 fallback 大腦 agent（對應 Decision: enabled=0 或列不存在時拒絕開新 session；Requirement: Missing or disabled agent row fails session open）。驗證：該測試紅燈，斷言錯誤路徑。

## 2. 共用解析：從 DB 組 backend

- [x] 2.1 實作 Decision: 建 session 時從 DB 讀列，不做記憶體 catalog 熱更新——提供依 agent 名稱從 SQLite 載入 `AgentConfig` 的查詢（單列或等價），缺列／disabled 回傳明確錯誤。驗證：1.2 相關測試變綠；可用 `cargo test` 針對該模組。
- [x] 2.2 實作 Decision: 依 DB 列動態組 AcpBackend，廢除「開機 backends map 當唯一真相」於 session 路徑——由 DB 列得到 profile／effective_command／effective_args 並建構 `AcpBackend`（或等價 `AgentBackend`）。驗證：1.1 中 profile／command 斷言變綠。

## 3. 接上聊天與排程

- [x] 3.1 讓 `Brain` 開／重建 session（含 resume 失敗改開新、force_new、`/agent`）走 DB 解析，不再用開機 catalog／backends 當 profile／command 來源（Requirement: Open or rebuild ACP session reads agent row from SQLite）。驗證：brain 層測試覆蓋「快取舊、DB 新 → 新 session 用 DB」為綠。
- [x] 3.2 實作 Decision: 排程與聊天共用同一解析函式——`Scheduler::run_agent` 每次 open 走同一 DB 解析；保留排程列 `agent_model` 覆寫（Requirement: Scheduler agent runs use the same SQLite resolution）。驗證：scheduler 測試或共用解析測試斷言 model NULL／覆寫行為為綠。

## 4. 設定語意與收斂

- [x] 4.1 確認非 agent 設定仍須 apply（Requirement: Apply and restart runtime in-process 的非 agent 外部編輯語意不變）；agents 列變更不需 apply 即可在下次開 session 生效。驗證：既有 settings apply 測試仍過；必要時補一則文件或註解對齊 settings-web-ui delta，不改 UI 按鈕文案（Non-Goal）。
- [x] 4.2 跑相關 `cargo test`（brain／scheduler／settings／新模組）全部通過，並用手動檢查清單核對：改 `crm-devops` 後不重啟、`/reset` 後 log 出現 cursor／`agent` spawn。驗證：測試全綠；手動 log 一行符合預期。
