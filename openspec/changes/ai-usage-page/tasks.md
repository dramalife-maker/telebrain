## 1. 資料

- [x] 1.1 migration 新增 `ai_runs`（欄位、CHECK、`(ended_at)` 與 `(kind, ended_at)` 索引）；`docs/design` 的資料表文件同步。驗證：暫存資料庫跑 migration 前後的測試。
- [x] 1.2 [after: 1.1] `domain/usage`：用量紀錄、已回報判斷、token 加總、用途名稱（每個 RunKind 常數都有名稱）。驗證：表格測試，含新增 RunKind 沒有名稱時轉紅。
- [x] 1.3 [after: 1.2] `database/repository/ai_run.go`：寫入、依期間彙總（總數、依用途含排程拆分、依後端、時間格）、清理 90 天前。驗證：暫存資料庫的 repository 測試，含空格子、排程改名取最新名稱、全部未回報為 null。

## 2. 記錄

- [x] 2.1 [after: 1.2] 落實「Input tokens exclude the cache」：`domain.Usage` 加 `InputIncludesCache`，Codex 轉換時設 true，寫入時扣快取讀取。驗證：`services/agent/codex/events_test.go` 與寫入的單元測試；ACP 的假 agent 測試鎖住「不含快取」。
- [x] 2.2 [after: 1.2] 落實「Tool calls are counted per turn」：`Logged` 包裝 `OnEvent` 計數，每回合歸零，原回呼照舊。驗證：`runlog_test.go`，含沒有回呼、第二回合重新計數、事件仍送到原回呼。
- [x] 2.3 [after: 1.2] 落實「Schedule runs record their schedule」：`WithScheduleRef`／`ScheduleRefOf`，`runAgent` 帶上。驗證：`services/scheduler` 測試。
- [x] 2.4 [after: 1.3, 2.1, 2.2, 2.3] 落實「Every AI turn is stored as a usage row」：`Logged` 接 `Recorder`，取消後仍寫入、失敗只記 Warn；組裝處把 repository 接上。驗證：寫入失敗不影響回合、取消後仍有紀錄、沒有內容欄位的測試；`contract-tests/ai_run_log_test.go` 加查資料表。
- [x] 2.5 [after: 1.3] 落實「Usage rows are kept for 90 days」：啟動 1 分鐘後與每 24 小時清理。驗證：假時鐘測試 91 天刪、89 天留。

## 3. API 與畫面

- [x] 3.1 [after: 1.3] 落實「Usage API」：`application/usage`、`controllers/usage`、`GET /api/usage`。驗證：controller 測試與契約測試（期間、排程拆分、不認得的 range、null token、空格子）。
- [x] 3.2 [after: 3.1] 落實「Top navigation bar」與「Usage tool in the control panel」：導覽加 `用量`、`view=usage` 與 `section`、卡片、表格、後端列表、長條圖、空狀態、頁尾說明。驗證：`scripts/test-views.cjs`。

## 4. 文件與驗證

- [x] 4.1 [after: 2.4, 2.5, 3.2] `docs/subsystems` 補用量一節（資料表、口徑、清理）；`CHANGELOG.md` `[Unreleased]` 白話說明。
- [x] 4.2 [after: 4.1] `make test`、`make linter` 全綠（Linux CI 與 Windows）。
- [ ] 4.3 [after: 4.2] 擁有者實際使用：跑一天後用量頁看得到各排程與主對話；Cursor／Antigravity 若沒回報 token，畫面顯示「未回報」。

## 5. 合併前修正

- [x] 5.1 沒有選到用量時 `#view-usage` 不佔版面。驗證：「Usage takes no space on other tools」逐一檢查其他六個工具；`scripts/test-views.cjs` 既有的月曆格高測試恢復綠燈，不改該測試。
- [x] 5.2 工具計數在每回合開始時歸零。驗證：「Replayed tool calls are not counted」，`Resume` 期間送出工具事件的假後端測試。
- [x] 5.3 migration 1797800000 拿掉 `(kind, ended_at)` 索引（尚未部署，直接改原檔）。驗證：migration 測試確認只有 `ended_at` 索引。
- [x] 5.4 390px 寬的用途欄與長條圖標籤。驗證：「Labels at phone width」與用途欄寬度的畫面測試。
- [x] 5.5 後端回報負數 token 時該欄當作沒回報，其他欄照存。驗證：`NormalizedUsage` 表格測試。
- [x] 5.6 [after: 5.1, 5.2, 5.3, 5.4, 5.5] `docs/subsystems/foundation.md` 同步；`make test`、`make linter`、`test-views`、契約測試全綠。
- [x] 5.7 token 卡片加「其中快取讀取 n」一行（擁有者 2026-12-17 決定）。驗證：「Token card names the cache reads」，含 390px 寬不溢出。

## 6. 上版前小修

- [x] 6.1 長條圖放不下時預設停在最新那端。驗證：「Chart opens at the newest bucket」，含切換期間與頁面本身不捲動。
- [x] 6.2 `usageCount` 進位後滿 1000K 時寫成 1M（999,950 → `1M`）。驗證：邊界值測試。
- [x] 6.3 `services/inbox/telegram.go` 的 `settingsdomain` import 移到專案套件那一組。
- [x] 6.4 [after: 6.1, 6.2, 6.3] `make test`、`make linter`、`test-views`、`test-mini` 全綠。
- [x] 6.5 長條圖標籤從最新那格往回隔格標，最新那格一定有標籤且沒被框切掉。驗證：「Chart opens at the newest bucket」的最後一條標籤（近 30 天、今天、近 7 天），「Labels at phone width」仍通過。
