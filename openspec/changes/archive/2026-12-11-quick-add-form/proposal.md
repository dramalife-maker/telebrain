## Why

擁有者 2026-12-10 要重新設計控制台右下角「新增待辦」卡片：改成一般表單，欄位明確（狀態、類型、開始、期限、內文），不再用「第一行當標題」的單一文字框與今天／明天／沒有日期按鈕。原型 `prototype.png`（擁有者確認第三版）。

## What Changes

- 卡片改為表單：標題（單行）；狀態（未開始／進行中，預設未開始，左）與類型（下拉，預設一般，右）同一列；開始（日期時間，選填）與期限（日期，預設目前選取的日子、可清空）同一列；內文（選填，預設 10 行高、可拉高）；取消／新增按鈕（圖示優先）。
- 鍵盤：Ctrl+Enter（Mac 為 Cmd+Enter）新增，Esc 關閉；Enter 不再送出。
- 選到有參數的類型時，新增後自動開啟該待辦的完整編輯視窗補參數。
- 新增待辦 API 接受選填 `status`（`open`／`doing`）。

## Non-Goals

- 每日清單的單行輸入（「新增到今天，按 Enter」）。
- Mini App 的新增待辦。
- 編輯視窗本身。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `daily-planning`：修改「Quick add todo」。

## Impact

- Affected specs: daily-planning
- Affected code: views/index.html（#quick-add-card）、views/js/planning/todos.js（快速新增）、views/css/pages.css、controllers/todo（建立 DTO 加 status）、application/todo/command（建立時套用 status）
- 測試：scripts/test-views.cjs、controllers/todo 與 application/todo 測試、contract-tests（若有建立待辦斷言）