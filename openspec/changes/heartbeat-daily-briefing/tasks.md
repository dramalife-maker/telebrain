## 1. 實作

- [x] 1.1 加設定 `heartbeat.check_briefing`（預設關）與設定頁勾選（design「預告」）。驗證：domain/settings 測試；scripts/test-views.cjs 心跳設定案例。
- [x] 1.2 [after: 1.1] 落實「Heartbeat daily briefing」：`Snapshot` 讀待確認請求與 followup，`EvaluateBriefing`、`BuildBriefingPrompt`，tick 接上（design「事實由系統整理」「Prompt」）。驗證：情境「Briefing lists what may need the owner today」「Briefing once a day」「Briefing replaces the preview」。
- [x] 1.3 [after: 1.2] migration 1797100000：`heartbeat_notices.kind` 加 `briefing`（design「資料表」）。驗證：情境「Briefing once a day」。
- [x] 1.4 [after: 1.2] 依審查修正：簡報沒送出不擋其他提醒、只記事實列出的發現、簡報輪不給清單寫入工具（design「沒送出的簡報」「工具」）。驗證：情境「Briefing is tried once a day」「Briefing records only what its facts list」「Briefing run cannot write the checklist」。
- [x] 1.5 [after: 1.4] 依第二次審查修正：簡報不涵蓋只提一次的 `due_today`；簡報輪改由 `Turn.Briefing` 旗標判斷；文字送出、附件失敗的簡報算送出（design「沒送出的簡報」）。驗證：情境「Briefing records only what its facts list」「Briefing whose files failed counts as sent」。

- [ ] 1.6 [after: 1.5] 擁有者 2026-12-12 決定：`check_briefing` 預設開（新安裝與既有未存值皆開）；移除 `heartbeat.check_preview`（設定、Config、設定頁開關、preview 檢查與其提示，行事曆排程只經由簡報）；migration 刪 app_settings 的 `heartbeat.check_preview` 列（design「移除預告」）。驗證：情境「Schedules come only with the briefing」、修改後的「Heartbeat preset checks」「Heartbeat defaults and settings section」、migration 暫存 DB 測試（插入該列＋其他 heartbeat 列，Up 兩次只刪該列）、test-views 設定區只剩四個檢查開關。
- [ ] 1.7 [after: 1.5] 補測試：情境「Unsent briefing leaves the listed findings for the next tick」（pm2 變異「record 把 listed[:1] 改 listed」目前測不出）。
- [ ] 1.8 [after: 1.6] 文件：AGENTS.md 心跳段（`PartlyDelivered` 也適用一般心跳：文字送出、附件失敗會記錄並計一則；預告已併入簡報）；README 心跳段改為獨立短命 session 與每日簡報。

## 2. 整體驗證

- [ ] 2.1 [after: 1.8] `make build`、`make test`、`make linter` 通過；scripts/test-views.cjs 通過；`CHANGELOG.md` Added 一句白話。

## 3. 擁有者驗收

- [ ] 3.1 [after: 2.1] 打開每日簡報觀察數天：簡報每天只來一次、挑的事合理、回覆編號主對話接得上。
