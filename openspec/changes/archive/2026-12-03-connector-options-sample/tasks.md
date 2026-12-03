## 1. 後端

- [x] 1.1 落實 Requirement「Options fetch errors show where lists are」：`ParseOptions` 結構化找不到時改讀文字 JSON；錯誤列出最多 5 個清單路徑（不含值）；抓選項失敗時寫 WARN 日誌（連接器、參數、tool、錯誤，無金鑰與回傳）。驗證：單元測試涵蓋兩個情境、沒有清單、路徑上限、錯誤不含值與金鑰。
- [x] 1.2 落實 Requirement「AI suggestion samples read-only option sources」：MCP 工具清單讀 annotations（`readOnlyHint`、`destructiveHint`）進 `RemoteTool`；唯讀判定；結構描述（只有路徑、型別、鍵名，3 層、每層 50 鍵）；第二次 agent 呼叫挑路徑；用挑的路徑實際解析，成功才採用並回傳 `options`，失敗回 `options_note`；整體不超過既有逾時。驗證：單元測試涵蓋三個情境，以及呼叫失敗、agent 失敗、解析失敗時保留原路徑且建議仍成功、逾時；契約測試用假 MCP 驗證「Paths come from the real result」。

## 2. 前端

- [x] 2.1 [after: 1.1, 1.2] `views/js/settings/todo-sync.js`：建議回傳 `options` 時直接填下拉、不再另外 options-preview；顯示 `options_note`；錯誤裡的清單路徑做成可點的控制項，點下就把 `list_path` 設成該路徑並重新抓取。驗證：test-views 涵蓋建議帶回選項、顯示 options_note、點路徑後重抓成功；既有連接器情境不放寬斷言。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] `make build`、`make test`、`make linter`、`make wire` 通過；`scripts/test-views.cjs` 通過；`make contract-test` 全綠；`spectra validate connector-options-sample`。
- [x] 3.2 [after: 3.1] 擁有者在系統匣對實際連接器重新跑一次「連線並自動設定」，確認「專案」選項抓得到。（擁有者 2026-12-03 決定略過實測、封存，外部同步之後重新構思）
