## Why

2026-11-27 擁有者決定把 AI Provider 獨立成一層資料（B 方案）。setup-wizard 系列已經在畫面上把 profile 稱為 AI Provider（A 方案），但「怎麼啟動這個工具」，也就是指令和參數，目前仍存在每個 Agent 上：同一個工具建了 3 個 Agent，就要寫 3 次，而且沒有地方放分帳號用的環境變數。擁有者預計之後要用不同設定資料夾分出公司帳號和個人帳號（例如 `CLAUDE_CONFIG_DIR`、`CODEX_HOME`）。

## What Changes

- 新增 `providers` 表。每筆有自己的 id，另存 `kind`（claude-code、cursor、agy、kiro、codex），以及顯示名稱、指令路徑、啟動參數、環境變數。指令留空就用 kind 的預設值；參數為 NULL 時也用預設值。
- 資料層允許同一個 kind 有多筆。本份不提供新增、刪除、改名 Provider 的畫面：5 種預設 Provider 已經預建，額外的 Provider 只會在遷移時產生。多帳號要用到時，再另開規格做管理畫面。
- 新安裝與遷移都預先建好 5 種 kind 的預設 Provider，不提供停用開關。
- **BREAKING**：`agents` 表改成以 `provider_id` 引用 Provider，移除 `profile`、`command`、`args_json`。Agent 只留名稱、provider_id、模型、effort、good_at、enabled，沒有額外參數。
- 遷移：同一個 kind 的 Agent，依「指令＋參數」組合分組；等於 kind 預設值的接到該 kind 的預設 Provider，其他每種組合另建一筆 Provider（名稱例如「Claude Code (2)」），行為不變、不丟設定。
- 環境變數一律當機密：設定 API 回傳時遮罩，存回遮罩值時保留原值；存放方式比照現有機密欄位，log 不印出值。
- **BREAKING**：設定 API 新增 `providers`，`agents` 不再帶 `command`、`args`、`profile`，改帶 `provider_id`；舊格式依未知欄位規則拒絕。
- 啟動 agent 時，指令、參數、環境變數都取自 Provider；模型清單仍以 kind 為 key。
- 設定頁 AI Provider 分頁加入可編輯的指令、參數、環境變數；Agent 編輯器的「AI Provider」改成選一筆 Provider。
- 排程、任務、followup 以名稱引用 Agent 的方式不變。

## Impact

- 影響規格：`settings-sqlite-store`、`setup-wizard`、`go-session-storage`。其他舊規格裡提到 agent 的 command／profile 的段落，屬於當時的歷史描述，不在本次修改範圍。
- 影響程式：`cmd/rdbms/migrate`（新 migration、`schema.sql`）、`database/models`、`database/repository/settings.go`、`domain/settings`（`AgentConfig`、`ProfileDefaults`、secrets、validate）、`services/agent`（resolver、registry、設定精靈握手若用到 command）、`application/settings`、`controllers/settings`、`views/`（AI Provider 分頁、Agent 編輯器、設定精靈存檔）、`contract-tests/harness`（寫入 agents 的方式）、文件。
- 資料庫：需 DBA 審查遷移；執行前沿用既有的自動備份。
- Kiro 移除、Codex 唯讀沙盒各自另開規格，排在本份之後。
