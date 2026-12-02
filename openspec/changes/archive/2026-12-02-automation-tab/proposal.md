## Why

擁有者 2026-12-02 決定先做資訊架構改版裡的「自動化」分頁（總覽與行事曆合併仍等使用者回饋）。排程、追蹤事項、外部同步現在分散：排程是獨立分頁、追蹤事項只在總覽「進行中工作」看得到、外部同步藏在設定頁。擁有者確認原型（本 change 的 `source/automation.html`／`automation.png`），並接受 pm1 預設：追蹤事項只查看、待辦類型留在設定頁。

## What Changes

- 頂部導覽的「排程」改名「自動化」；分頁內左側子選單：排程、追蹤事項、外部同步，各附狀態摘要（排程數、進行中追蹤數、外部同步錯誤數）與一句說明。舊網址 `?view=schedule` 仍開到自動化的排程。
- 排程：沿用現有清單與詳細，加狀態篩選（全部／啟用中／已暫停）。
- 追蹤事項（新入口，唯讀）：依狀態（進行中／已完成／已放棄）列出，顯示標題、agent、專案、下次確認時間、第幾次、完成摘要。
- 外部同步：從設定頁搬來（設定頁移除該區）；上方同步間隔、立即同步、新增外部同步（沿用 `connector-editor-redesign` 的三步對話框）；每個連接器一張卡片：啟用、套用的類型、上次同步結果、選項更新時間、缺參數待辦數；「預設連接器」設定一併搬來。
- `GET /api/followups` 擴充：選填 `status`（`active` 預設、`done`、`abandoned`），回應多 `status`、`agent_type`、`project`（名稱或 null）、`result_summary`；不帶參數時行為不變。
- 總覽「進行中工作」照舊。

## Non-Goals

- 追蹤事項的立即確認／放棄操作；總覽與行事曆合併；待辦類型搬移。

## Impact

- 影響規格：`control-console-shell`、`daily-planning`（MODIFIED「Active agent work API」）、`todo-sync-connectors`／`settings-web-ui`（外部同步所在位置，盤點後 MODIFIED）。
- 影響程式：`views/index.html`、`views/js/schedule/`、`views/js/settings/todo-sync.js`、`views/js/shell/nav.js`、`views/css/`、`controllers`／`application` 的 followups 查詢、`scripts/test-views.cjs`、契約測試。
- 依賴：`connector-editor-redesign` 完成後再做（同檔案）。
