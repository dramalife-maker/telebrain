## 0. 前置

- [x] 0.1 PR #19（`ai-usage-page`）已合併，main 已併進本分支。

## 1. 資料與領域

- [x] 1.1 落實「Studio records」：`domain/studio` 的工作室、session、事件型別與欄位限制；`domain/entityref` 與 `views/js/shared/entity-ref.js` 加 `W`（工作室）。驗證：名稱長度、重複名稱、狀態值的表格測試；`W-1` 解析、`S-1` 當工作室編號被拒。
- [x] 1.2 [after: 1.1] migration 建 `studios`、`studio_sessions`、`studio_events`（design「資料」的欄位、CHECK、外鍵與索引）；`database/repository` 的 repository；先派 dev:dba 審 migration。驗證：暫存資料庫的 repository 測試，含同時兩次指派只成功一次、狀態與 `ended_at` 不一致被 CHECK 擋下。
- [x] 1.5 [after: 1.2] `ai_runs` 新 migration 加 `studio_id`、`studio_name`，`usage.Run`、`Record`、`Since` 同步。驗證：migration 重跑、舊資料為 NULL 的測試。
- [x] 1.3 [after: 1.1] `services/agenthome` 建工作室資料夾 `<agent home>/studios/<id>/`。驗證：建立工作室後資料夾存在的測試。
- [x] 1.4 [after: 1.3] 實測 claude-code 開在工作室資料夾時會載入 `.claude/skills/<名稱>/SKILL.md`；沒有就改在 `SystemPrompt` 指出 skill 位置，並更新 design。驗證：本機用 claude-code 開一次窗口，看 skill 是否列出。

## 2. Session 與工具

- [x] 2.1 [after: 1.2] 落實「Assigning a task opens a fresh window」：`services/studio` 指派、開窗口、開場 prompt、`assigned`／`started` 事件。驗證：假 agent 的服務測試。
- [x] 2.2 [after: 2.1] 落實「Studio tools by role」：`RunRegistry.BeginStudioWindow`／`BeginStudioWorker`，工具依角色授權，結束即撤銷；閘門用 `scheduler.NewRunGate`。驗證：`services/mcp` 測試（worker 呼叫 spawn、窗口呼叫 send_message 都被拒）與閘門測試（寫 agent home 外且非可寫專案的檔案被拒、沒有可寫專案時指令被拒）。
- [x] 2.3 [after: 2.2] 落實「Window opens workers」：`studio_spawn` 與模型、強度檢查（模型目錄裡 claude-code 已啟用的模型、`checkModelValues`）。驗證：允許與拒絕的表格測試。
- [x] 2.4 [after: 2.3] 落實「Worker events reach the window by push」：自動事件、`studio_event`、窗口佇列與不可信區塊。驗證：忙碌時事件依序送達的測試。
- [x] 2.5 [after: 2.4] 落實「Window report goes to the coordinator」：`studio_report` 驗證、`report` 事件、結束窗口、送進 home session、重送與 `delivered_at`。驗證：超長欄位被拒、送不出去後重送、回合結束後才關閉窗口的測試。
- [x] 2.6 [after: 2.5] 落實「Window that ends without a report」：空等時提醒一次，提醒後仍沒交就標失敗並通知 home session。驗證：提醒一次、第二次標失敗、有 worker 在跑時不提醒的測試。

## 3. 停止、上限與清理

- [x] 3.1 [after: 2.2] 落實「Owner stops a studio session」：停止 API、取消、關閉、撤銷 token、通知窗口。驗證：服務測試。
- [x] 3.2 [after: 2.3] 落實「Studio limits」：全部 3 個 session、每工作室 2 個 worker、worker 60 分鐘、窗口 120 分鐘逾時。驗證：第四個 session 被拒、第三個 worker 被拒、worker 與窗口逾時、窗口 70 分鐘時不被停的測試（時間用相對時間判斷）。
- [x] 3.5 [after: 1.2, 2.5] 落實「Restart ends running studio sessions」。驗證：啟動時的標記與重送測試，重跑兩次不重複寫事件。
- [x] 3.3 [after: 1.2] 落實「Studio events are kept for 90 days」。驗證：清理測試。
- [x] 3.4 [after: 0.1, 2.1] 落實「Studio turns are recorded as usage」：RunKind `studio_window`、`studio_worker`、`studio_result` 帶工作室 id 與名稱；用量頁顯示用途名稱。驗證：`ai_runs` 寫入測試。

## 4. API 與控制台

- [x] 4.1 [after: 2.1, 3.1] `/api/studios` 路由：清單、新增、指派、回報已讀、停止；Origin 檢查照其他寫入路由。驗證：`controllers` 測試與契約測試。
- [x] 4.2 [after: 4.1] 落實「Studios tool in the control panel」與「Top navigation bar」：`views/js/studios/`、SSE topic `studios`、URL 狀態。驗證：`scripts/test-views.cjs`。

## 5. 驗證與文件

- [x] 5.1 [after: 2.5, 3.2] 契約測試（假 agent）：指派 → 窗口 spawn → worker done → 窗口 report → 資料庫有回報、home session 收到一則不可信區塊。
- [x] 5.2 [after: 3.1] 契約測試：停止後 session 被取消、token 失效、事件 `stopped`。
- [x] 5.3 [after: 3.2] 契約測試：第四個 session 被上限擋下。
- [x] 5.4 [after: 4.2] 新檔 `docs/subsystems/studios.md` 與 `AGENTS.md` 表格一列；`CHANGELOG.md` `[Unreleased]` 白話說明。
- [x] 5.5 [after: 5.4] `make test`、`make linter` 全綠；Windows 上跑契約測試。
- [x] 5.6 [after: 5.5] 擁有者實際跑一次：讓工作室整理某個專案的 TODO 清單，看回報在 500 字內、控制台狀態跟著變。

## 6. 部署後修正：選 AI Provider 與專案（2026-12-18）

- [x] 6.1 migration：`studios.provider_id` 與 `studio_projects`（照 design「AI Provider 與專案」），先派 dev:dba 審。驗證：暫存資料庫升級、重跑，既有工作室的 `provider_id` 為 NULL。
- [x] 6.2 [after: 6.1] 依 Provider 開 session，移除 `studioAgent`，資料夾改到資料目錄的 `studios/`，閘門用工作室的專案。驗證：「Studio works without an agent named claude-code」——測試環境的 agent 不可以叫 claude-code；寫入非工作室專案被拒、沒有可寫專案時指令被拒、加了可寫專案後允許。
- [x] 6.3 [after: 6.2] 落實「Editing a studio」與新增的 Provider 檢查：`PATCH /api/studios/{id}`、Provider kind 檢查、Provider 不存在時 409。驗證：controller 與服務測試。
- [x] 6.4 [after: 6.3] 控制台新增與編輯表單的 AI Provider 下拉與專案複選、詳情顯示、沒有 Provider 時的提示。驗證：`scripts/test-views.cjs`，含 390px。
- [x] 6.5 [after: 6.4] 契約測試的工作室流程改成 agent 名稱不是 claude-code 的設定；`docs/subsystems/studios.md` 同步；`make test`、`make linter`、`make wire`、`test-views`、`test-mini`、契約測試全綠。
