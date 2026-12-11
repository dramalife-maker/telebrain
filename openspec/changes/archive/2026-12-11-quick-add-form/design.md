## Context

- 現況：views/index.html:1210-1225 `#quick-add-card`（textarea `#qa-content`、日期按鈕 `#qa-dates`、取消／新增）；views/js/planning/todos.js:174-306（`updateQuickAddDates`、送出把第一行當 title、`qaChosenDate` 當 `due_at`、Enter 送出、Shift+Enter 換行、關閉保留草稿、失敗保留並顯示錯誤）。
- 原型：openspec/changes/quick-add-form/prototype.png（擁有者確認）。
- 編輯視窗的狀態分段鈕 `.todo-editor-seg`（views/index.html:1162-1170）、類型下拉、開始 `datetime-local`、期限 `date` 可沿用樣式與類型清單來源。
- 建立 API：controllers/todo/dto/dto.go:163-168 建立 DTO 有 title、content、type_id、start_at、due_at、params，沒有 status；更新 DTO 有 status。

## Decisions

- 版面照原型：標題 → [狀態 | 類型] → [開始 | 期限] → 內文 → 底部（提示「Ctrl+Enter 新增 · Esc 關閉」＋取消、新增）。欄位標籤在上方；選填欄位標「（選填）」。
- 狀態用分段鈕（同編輯視窗樣式），只有「未開始」「進行中」，預設未開始。
- 類型下拉的選項與順序同編輯視窗，預設「一般」。
- 期限預設為目前選取的日子（總覽為今天；行事曆選了別天就是那天），可清空＝沒有期限；開始預設空白。
- 內文 `rows=10`，可垂直拉高。標題必填：空白時「新增」停用。
- 鍵盤：Ctrl+Enter／Cmd+Enter 在卡片任一欄位送出；Esc 關閉；Enter 在標題欄不送出（不做任何事），在內文換行。
- 關閉保留草稿（所有欄位）；送出成功後清空並關閉；失敗保留並顯示 API 錯誤（沿用 `#qa-error`）。
- 送出內容：`title`、`content`、`status`（`open` 時可省略）、`type_id`（一般可省略）、`start_at`、`due_at`。
- 選到的類型有參數定義時：建立成功後立刻開啟該待辦的完整編輯視窗（同點擊待辦開啟的那個）。
- 新增完成的復原提示（約 6 秒）照舊。
- API：建立待辦的 DTO 加選填 `status`，只接受 `open`、`doing`；其他值回 400；省略為 open。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - test-views：版面欄位與順序、預設值（狀態未開始、類型一般、期限為選取日、開始空白、內文 10 行）、Ctrl+Enter 送出、Enter 不送出、Esc 關閉保留草稿、失敗保留並顯示錯誤、選有參數類型後開啟編輯視窗、送出 payload 正確。
  - controllers／application 測試：建立帶 status=doing 成功、status=done 回 400、省略為 open。
  - 契約測試（`GOWORK=off`）。