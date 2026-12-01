## 0. 資料庫審查

- [x] 0.1 遷移設計先經 `dev:dba` 審查（2026-11-28 完成），審查結論已寫進 1.1、1.2、4.1，照審過的做法做。

## 1. 資料庫與網域

- [x] 1.1 [after: 0.1] 落實 Requirement「AI Providers hold how a tool is launched」「Agents reference a provider」「Migration groups agents into providers without changing behavior」：新增版本化 migration 建 `providers`，預建 5 筆預設 Provider，依「有效指令＋參數」把現有 agents 分組指派 provider，必要時建「<顯示名> (2)」等額外 Provider，然後把 `agents` 改成只留 name、provider_id、model、effort、good_at、enabled；`schema.sql` 同步。停止讀寫舊欄位的程式必須和 migration 放在同一批。DBA 審查要點：
  - `sessions.agent` 有 FK 引用 `agents(name)`（`ON UPDATE CASCADE ON DELETE SET NULL`，由 migration 1795181517 建立）；schedules、followups、`app_settings.brain_agent` 只存名稱文字，沒有 FK。`rebuildTable(agents)` 會因為被引用而拒絕；不可以自己做「建新表 → DROP → 改名」，那樣會靜默清空 `sessions.agent`。做法是在同一個交易內依序做三次 `rebuildTable`，FK 全程開著、不動 PRAGMA：(a) 重建 `sessions`，暫時拿掉 `agent` 的 REFERENCES；(b) 重建 `agents`，改成新結構；(c) 再重建 `sessions`，把 FK 和 `idx_sessions_conversation` 加回原樣。`sessions` 的定義在 migration 裡寫死一份，不從 `sqlite_master` 讀字串來改寫。測試要確認遷移後 `sessions.agent` 每一筆都不變，FK 清單也與遷移前相同。
  - `schema.sql` 改成最終的 `providers`、`agents` 結構並含 5 筆預設種子；既有的 migration 1795181516 要加上 `hasColumn(agents, profile)` 防護，否則在新庫上會去複製不存在的 `profile`。
  - 新 migration 開頭：`agents` 沒有 `profile` 欄位就跳過重建。步驟：`CREATE TABLE IF NOT EXISTS providers` → 以 `INSERT OR IGNORE` 和明確的 id 1..5 種入預設值 → 用 Go 做分組 → 寫入暫存對應表 → `rebuildTable(agents)`，用子查詢從對應表取 provider_id → 刪掉暫存表。種子要在重建之前。
  - 分組用 migration 內凍結的一份預設值，不要 import `domain`。有效指令是 `TrimSpace(command)`，空的就用預設；有效參數是 `args_json` 解碼的結果，NULL 就用預設。以（kind、指令、正規化後的參數 JSON）為 key；等於預設值的接預設 Provider；其他依 `MIN(rowid)` 排序後建「<顯示名> (n)」，存入明確的有效指令和參數。`args_json` 壞掉時整個 migration 失敗。
  - FK 由連線 pragma 開啟（`pkg/rdbms/open.go`），交易內不要動 `PRAGMA foreign_keys`；`rebuildTable` 結束時會跑 `foreign_key_check`。
  - 約束：`providers.id INTEGER PRIMARY KEY AUTOINCREMENT`；`name` UNIQUE 且 `CHECK(length(trim(name))>0)`；`kind` CHECK 5 值；`CHECK(json_valid(env_json) AND json_type(env_json)='object')`；`CHECK(args_json IS NULL OR (json_valid(args_json) AND json_type(args_json)='array'))`；`agents.provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE RESTRICT`，並建 `idx_agents_provider_id`。
  - 存檔時 providers 用 upsert，不可以全刪再重建。順序：刪掉被移除的 agents → upsert providers → upsert agents → 刪掉被移除的 providers。
  - 「某 kind 的預設 Provider」取該 kind id 最小的那筆。
  驗證：migration 測試（暫存資料庫）涵蓋「新庫 5 筆預設」「全是預設值的 agents 接到預設 Provider」「自訂 command 另建 Provider 且有效 argv 不變」「兩個 agent 共用同一組自訂設定時只建一筆」「args_json NULL 與 [] 的差別保留」「重跑 no-op」「`foreign_key_check` 乾淨」，另外比對每個 agent 遷移前後的有效 argv 完全相同：遷移前依舊規則從舊列計算，遷移後用真正的 resolver 從 Provider 計算。fixture 要涵蓋已展開的預設值、空 command、只有空白的 command、NULL args、`[]`、自訂 args、codex 的 `[]`，以及兩個 agent 共用同一組自訂設定。
- [x] 1.2 落實 Requirement「Provider environment variables are secrets」：環境變數的遮罩與遮罩值保留比照現有機密欄位（`domain/settings/secrets.go`）；log 不印出值，包括 GORM 和 `pkg/rdbms/observe` 的 SQL log 裡的綁定參數，要確認不會印出 `env_json`。驗證：單元測試涵蓋讀取遮罩、存回遮罩值保留原值、新值覆寫、刪除變數，以及在 log 輸出中搜尋不到值。

## 2. 設定 API 與啟動

- [x] 2.1 落實 Requirement「Settings API carries providers」與修改後的「Agent args null means profile defaults」：`domain/settings` 的 Config 加 `providers`，`AgentConfig` 改帶 `provider_id`；嚴格解碼拒絕 agent 的 `command`、`args`、`profile`；存檔驗證 provider_id 存在、Provider 名稱不重複、kind 合法。驗證：解碼與存檔單元測試。
- [x] 2.2 `services/agent` 的 resolver 改從 Provider 取 kind、有效指令、參數與環境變數（附加到行程環境）；brain、排程、任務、followup、短命 agent、設定精靈的握手都走同一條路徑。驗證：單元測試涵蓋預設 Provider、自訂指令、環境變數真的傳進子行程（用假 agent 回報環境變數）。

## 3. 前端

- [x] 3.1 落實 setup-wizard 的 Requirement「AI Provider tab edits launch settings」：AI Provider 分頁加入指令、參數、環境變數的編輯（環境變數以名稱加遮罩值顯示）；Agent 編輯器的「AI Provider」改成選 Provider（顯示名稱，值為 id）；「用這個 Provider 建立 Agent」帶 provider_id；精靈存檔改用所選 kind 的預設 Provider。驗證：`scripts/test-views.cjs` 涵蓋編輯環境變數、遮罩顯示、Agent 選 Provider、從分頁建立 Agent、精靈存檔內容。

## 4. 契約測試與文件

- [x] 4.1 `contract-tests/harness` 改成用 Provider 設定假 agent 的指令（harness 目前有用 raw SQL 寫 `agents` 的地方，要一併改掉）；需要不同假 agent 的情境就建多筆 Provider；新增契約測試：Provider 環境變數傳進假 agent、舊格式存檔被拒。README、AGENTS.md、`docs/design/` 中 agents 欄位的說明同步更新。

## 5. 整體驗證

- [x] 5.1 [after: 1.1, 1.2, 2.1, 2.2, 3.1, 4.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）；以真實資料庫的本機暫存副本跑一次 migration，確認 5 筆預設 Provider、5 個 agent 都接到預設 Provider、其他設定不變，用完刪除副本。

## 6. 擁有者驗收

- [x] 6.1 [after: 5.1] 重啟後，擁有者在設定頁看到 5 個 AI Provider，各 Agent 都指到正確的 Provider，大腦、排程照常運作。
