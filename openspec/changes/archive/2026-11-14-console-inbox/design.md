## Context

- `inbox-http-api` 提供 `GET /api/inbox`（`enabled`、`last_digest_at`、`next_digest_at`、`pending_count`、`candidates[]`、`advice[]`，各含 `expired`，時間為 UTC）與 `POST /api/inbox/candidates/{id}/accept|dismiss|restore`、`POST /api/inbox/advice/{id}/dismiss|restore`；accept 可能十幾秒，409 處理中、502 sink 失敗、504 逾時。
- 導覽在 `src/static/index.html` 的 `nav.tools`，工具切換在 `showTool`（`src/static/js/shell/nav.js`），網址在 `resolveView`／`writeView`（`src/static/js/shell/url.js`）；全站輪詢為 `app.js` 的 `setInterval(refreshShell, POLL_MS)`。
- 復原提示為總覽的 `#todo-toast`（`showTodoToast(text, onUndo)`，`src/static/js/planning/todos.js`），6 秒後隱藏、只顯示最新一則。
- 時間格式化可用 `scheduleTimeText(utc, tz)`（`src/static/js/schedule/rule.js`）。

## Design Source

- Source：`docs/design/mockups/ComboInbox.dc.html`（定案畫板「收件匣」），規則見 `docs/design/console.md` §2-6、§2-7、§3「收件匣」。
- Cache：`.spectra/design-cache/console-inbox/ComboInbox.dc.html`

| 元素 | 值 |
| --- | --- |
| 清單欄 | `flex: 1 1 320px; max-width: 400px`，白底，右邊 `#E4E4E7` |
| 欄頭 | padding `18px 20px 12px`，下邊 `#E4E4E7`，gap 4px；標題 `收件匣` 18px/600；摘要行 12px `#52525B` |
| 分組標題 | padding `14px 20px 6px`，12px/600 `#52525B`，右側數量 400 |
| 已過期分組 | 收合控制同分組標題樣式，右側 `<n> · 不計入待處理` |
| 清單列 | padding `10px 20px 10px 17px`，左邊條 3px（選中 `#2449D8`），選中底 `#EEF2FF`，`aria-current`；第一行標題 500（處理中右側轉圈），第二行來源 12px `#52525B`，皆單行省略 |
| 分組空狀態 | padding `4px 20px 8px`，13px `#52525B` |
| 詳情欄 | `flex: 999 1 560px`，padding `24px 32px 56px`，gap 16px |
| 全部處理完 | 寬 560px、padding `40px 0`；標題 `都處理完了` 20px/600；說明 `#3F3F46` 行高 1.7 |
| 處理中說明 | `正在交給大腦整理成待辦，可能要十幾秒；可以先處理其他項目。` |

## Goals / Non-Goals

**Goals:**

- 在控制台完成收件匣的候選與建議處理，與 Telegram 狀態一致。

**Non-Goals:**

- 討論面板、總覽入口、手機返回、後端修改。

## Decisions

### 已過期用原生 details

「已過期」分組用 `<details>`／`<summary>`，預設不展開；`summary` 內不放標題元素，文字為 `已過期 <n> · 不計入待處理`。原生元件自帶鍵盤與展開狀態，不另寫 `aria-expanded` 切換。

### 複製草稿

`複製草稿` 以 `navigator.clipboard.writeText` 寫入草稿全文；結果文字（`已複製`／`複製失敗`）寫在按鈕旁、按鈕之外的 `role="status"` 元素，約 2 秒後清空；按鈕不因回饋而停用。控制台以 http://127.0.0.1 或 Tauri 提供，皆為安全環境；寫入被拒時顯示 `複製失敗`。

### 復原提示共用

把 `showTodoToast` 一般化為全站共用（同一個 `#todo-toast` 元素，函式名稱保留以免動到既有呼叫），收件匣略過時呼叫它。倒數在焦點位於提示內（例如鍵盤移到 `復原`）時暫停，焦點離開後重新開始 6 秒。

### 處理中狀態

加入待辦送出後該列標題旁顯示轉圈、詳情的 `加入待辦` 改為 `加入中…` 並停用、顯示處理中說明；其他項目仍可選取與操作。可同時處理多筆。完成後該筆從清單移除並選下一筆；失敗（502／504）在詳情紅底區塊顯示錯誤並恢復按鈕；504 的訊息補上 `可稍後重新整理確認結果。`。

### 網址與輪詢

`view=inbox`，`section` 為 `candidate-<id>` 或 `advice-<id>`；不存在時選第一筆，清單為空時顯示「都處理完了」。徽章在 `refreshShell` 時一併呼叫 `GET /api/inbox` 更新（失敗時保持上次值）；收件匣頁開啟時，輪詢結果的新項目加入清單但不改變目前選定。

### 草稿占位標示

回覆草稿中符合 `\[請填入[^\]]*\]` 的片段以 `<mark class="draft-placeholder">` 呈現（黃底虛線），標題旁顯示 `有 <n> 處要你自己填`；以文字節點組裝，不用 `innerHTML` 插入草稿內容。

## Implementation Contract

**Behavior**

- 導覽在行事曆與排程之間顯示 `收件匣` 與徽章；點擊開收件匣頁。
- 左欄依序：摘要行（`上次摘要 <時間> · 下一次 <時間>`，時間為 `scheduler.timezone`；無值時省略該段）、`待確認 <n>`、`建議 <n>`、`已過期`（收合）。
- 候選詳情：標題（label）、來源（聊天 · 話題 · 訊息時間）、原文、`加入待辦`、`略過`。
- 建議詳情：`建議 #<id>`、來源、摘要、事實（有才顯示）、下一步建議、待釐清問題（`待釐清問題 · <n>`）、回覆草稿（占位標示與數量、`複製草稿`）、`略過`。
- 略過：該筆移出清單、提示 `已略過「<標題>」` 與 `復原`；復原呼叫 restore 並放回清單。
- 收件匣未啟用：詳情欄顯示 `收件匣尚未啟用` 與前往 `設定 › 收件匣規則` 的連結，徽章不顯示。

**Interface**

- 全域函式：`refreshInbox()`、`renderInboxDetail(section)`、`updateInboxBadge(pendingCount)`；`showTool('inbox', section)`。
- 新檔 `src/static/js/inbox/list.js`、`src/static/js/inbox/detail.js`，於 `index.html` 在 `schedule/` 之後、`data/` 之前載入。

**Failure modes**

- `GET /api/inbox` 失敗：清單欄顯示錯誤，徽章保持上次值。
- 操作 404：重新載入清單；400（已處理過）：提示 `這則已在 Telegram 處理過` 並重新載入。

**Acceptance criteria**

- `node scripts/test-control-panel.cjs`（route mock）：導覽順序與徽章（3、0、未啟用）、分組與數量、已過期收合且不計入、候選加入成功與處理中狀態與失敗、略過與復原（含焦點在提示內暫停倒數）、建議詳情各段與占位標示數量、複製草稿（成功與被拒）、網址 section 還原與未知 id、都處理完了、未啟用狀態、1440／1024／390 無文件層級水平溢位。
- 既有總覽復原提示測試不改期望值且通過。

**Scope boundaries**

- In：`src/static/` 收件匣頁與導覽、復原提示共用化、測試、文件。
- Out：任何 Rust、討論面板、總覽入口。

## Risks / Trade-offs

- [輪詢多一個請求] → 與既有 `refreshShell` 同週期，回應為本機資料庫查詢。
- [同時處理多筆加入] → 後端 inflight 鎖防同一筆重複；不同筆可並行。
