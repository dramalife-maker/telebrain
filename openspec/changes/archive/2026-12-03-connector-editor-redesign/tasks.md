## 1. 後端

- [x] 1.1 [after: connector-param-options] 落實 Requirement「AI suggestion proposes parameters and instructions」：擴充 suggest 的提示詞與回應結構（建議參數含 `options_source`、建立工具欄位對應、狀態對應、說明草稿），解析與驗證照既有不可信回合規則（建議內容只當草稿、不自動存）。驗證：單元測試以假分析結果涵蓋新欄位解析、欄位缺漏與格式錯誤的處理；契約測試以假 MCP 伺服器與假大腦驗證回應含建議參數與草稿。

## 2. 前端

- [x] 2.1 [after: 1.1] 落實 Requirement「Three-step connector dialog」：依 `source/connector.html` 重做 `views/index.html` 的連接器編輯（新增與編輯共用，取代側邊抽屜）與 `todo-sync.js`；三步流程、工具與欄位下拉、對照表、就地參數（選項與重新抓取用 `connector-param-options` 的 API）、狀態下拉（schema 有列舉時）、進階區保留原始範本編輯、試推、類型勾選與說明草稿（存檔時同步更新類型）。建議失敗時退回空白對照表。驗證：test-views 涵蓋規格情境、編輯既有連接器帶出原設定、進階區修改原始範本後對照表同步或標示、類型說明儲存；調整既有連接器情境（不放寬斷言）。
- [x] 2.2 [after: 2.1] 落實 MODIFIED Requirement「Parameter editing in the settings page and console」：主控台待辦編輯視窗的參數欄位有快取選項時改下拉（label 顯示、value 儲存、原值不在清單仍顯示）。驗證：test-views 情境「Choose a project from cached options」與原值不在清單。

## 3. 規格盤點

- [x] 3.1 盤點 `openspec/specs/todo-sync-connectors/spec.md`（及 `settings-web-ui`）裡描述舊抽屜、5 步流程、suggest 回應格式的 requirement，在本 change 加 MODIFIED／REMOVED delta；寫前先 grep 確認 requirement 所在 capability。驗證：`spectra validate connector-editor-redesign`。

## 4. 整體驗證

- [x] 4.1 [after: 2.2, 3.1] `make build`、`make test`、`make linter`、`make wire` 通過；`scripts/test-views.cjs` 通過；`make contract-test` 全綠；在系統匣視窗實際走一次新增連接器（用假或測試用 MCP 服務）。（擁有者 2026-12-03 決定略過實測、封存，外部同步之後重新構思）
