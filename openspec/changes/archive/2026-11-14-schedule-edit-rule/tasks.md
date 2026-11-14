## 1. 後端

- [x] 1.1 實作「Panel edits the schedule rule and kind」：`UpdateScheduleRequest` 新增可選 `cron`、`is_recurring`（只帶其一回 400），規則驗證與 MCP `schedule_edit` 共用同一函式（抽到 `src/schedule_create.rs`，`schedule_edit` 錯誤文字不變），從現在重算 `next_run`、已過期回 400、`paused_at` 不動；以是否帶 `agent` 設定 `kind` 並在 static 時清除 agent／模型／專案；已結束排程回 400。驗證：`src/settings/tests.rs` 涵蓋 Change a weekly rule to daily、Rule without is_recurring、Paused schedule keeps paused、Agent schedule becomes a reminder 與已結束排程，MCP `schedule_edit` 既有測試期望值不變且通過。

## 2. 前端

- [x] 2.1 抽出共用規則編輯器：把 `src/static/js/schedule/create.js` 內的規則編輯器（形狀解析、cron 組合、多時間分鐘檢查、進階 cron、preview 呼叫）移到新檔 `src/static/js/schedule/rule-editor.js`，於 `index.html` 在 `create.js` 與 `detail.js` 之前載入，新增排程卡片改用它，行為不變。驗證：`schedule-nl-create` 的新增卡片測試全數不改期望值且通過。
- [x] 2.2 [after: 1.1, 2.1] 實作修改後的「Read-first schedule fields」：詳情新增「執行方式」（按鈕組，切換時顯示／隱藏 Agent、模型、專案並套用大腦 agent、跟隨選項與（無））與「重複」（先讀顯示白話規則，修改時用共用規則編輯器並顯示 preview 下次執行或錯誤、錯誤時停用儲存；已結束排程不可修改），儲存送出 `cron`／`is_recurring`（僅在重複有修改時）與依執行方式決定是否帶 `agent`。驗證：`scripts/test-control-panel.cjs` 涵蓋 Change the rule（斷言 PUT body）、Switch to a reminder、已結束排程的重複列不可修改。
- [x] 2.3 [after: 2.2] 實作修改後的「Pause, resume and delete from the schedule detail」：一次性排程過期的恢復錯誤附加 `請先在「重複」修改時間。`。驗證：測試涵蓋 Expired one-time resume 的新文字與 Fix an expired one-time schedule（改時間儲存後恢復成功）。

## 3. 文件與驗收

- [x] 3.1 [after: 2.3] `docs/design/frontend.md` 加入 `schedule/rule-editor.js` 與載入順序；`docs/design/implementation-gap.md` 排程節移除「網頁 PUT 不能改時間」的註記；`cargo test`、`cargo clippy --all-targets`、`cargo fmt --check`、`node scripts/test-control-panel.cjs` 通過；1440／390 截圖（repo 外）檢查詳情的執行方式與重複列。
