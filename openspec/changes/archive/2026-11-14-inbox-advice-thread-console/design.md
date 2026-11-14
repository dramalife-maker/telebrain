## Context

- 建議詳情由 `src/static/js/inbox/detail.js` 渲染（摘要、事實、下一步、待釐清問題、回覆草稿與占位標示、複製、略過），內容以文字節點組裝。
- `inbox-advice-thread-api` 提供：`GET /api/inbox/advice/{id}/thread`（`messages[{id, role, text, via, created_at}]`、`proposal{reply_draft, created_at}|null`、`answers{"<index>": answer}`、`reply_draft`、`busy`）、`POST /api/inbox/advice/{id}/messages`（202）、`POST .../proposal/adopt|discard`。時間為 UTC。
- 全站輪詢：`app.js` 的 `setInterval(refreshShell, POLL_MS)`；時間格式化 `scheduleTimeText(utc, tz)`。

## Design Source

- Source：`docs/design/mockups/ComboInbox.dc.html`（收件匣畫板右側討論面板與提議區）。
- Cache：`.spectra/design-cache/inbox-advice-thread-console/ComboInbox.dc.html`

| 元素 | 值 |
| --- | --- |
| 面板 | `flex: 1 1 340px; max-width: 460px; height: 700px`，column flex，白底，邊 `#E4E4E7`，圓角 12px，`overflow: hidden` |
| 面板標頭 | 標題 `和大腦討論 #<id>`，右側 `<n> 則` 400 `#52525B`；說明 12px `#52525B` |
| 訊息區 | `flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column-reverse; background: #FAFAFA`；內層 padding 16px、gap 14px |
| 日期分隔 | flex、gap 10px、12px `#52525B`，兩側 1px `#E4E4E7` 線，文字 `今天`／`昨天`／`M/D` |
| 訊息泡泡 | `max-width: 88%; padding: 9px 12px; border-radius: 10px; line-height: 1.7; white-space: pre-wrap`；使用者靠右（底 `#18181B` 字白），大腦靠左（白底、邊 `#E4E4E7`）；下方 12px `#52525B` 註記 `<時間> · Telegram|控制台` |
| 空狀態 | 13px `#3F3F46` 行高 1.7：`還沒有討論。回答左邊的問題或要求改草稿，大腦會提議新版草稿；在 Telegram 回覆那則訊息也會出現在這裡。` |
| 思考中 | flex gap 8px，13px `#52525B`，轉圈 ＋ `大腦思考中，可以先去處理其他項目` |
| 輸入列 | padding 12px，上邊 `#E4E4E7`，flex gap 8px `align-items: flex-end`；label `回覆建議 #<id>`（視覺隱藏）；`送出` 主要按鈕 13px padding `7px 14px` |
| 提議區 | `max-width: 760px`，邊 `#86EFAC`，底 `#F0FDF4`，圓角 10px，padding `14px 16px`，gap 10px；標題 12px/600 `#166534`；草稿行高 2；改動片段底 `#DCFCE7` 字 `#166534`、圓角 4px |
| 提議按鈕 | `採用新草稿`（底 `#18181B` 字白）、`保留原本`（白底邊 `#D4D4D8`），13px padding `7px 14px` 圓角 6px |
| 已回答標示 | 問題後 `✓ 已回答` 12px 字 `#166534` 底 `#DCFCE7` padding `0 6px` 圓角 4px；答案以次要文字顯示在問題下方 |

## Goals / Non-Goals

**Goals:**

- 在控制台與大腦討論建議，與 Telegram 同一串；採用大腦提議的草稿。

**Non-Goals:**

- 後端、編輯訊息、手機返回、獨立聊天室。

## Decisions

### 版面

建議詳情改為兩欄 flex-wrap：左為原詳情（`max-width: 760px`），右為討論面板（見 Design Source）。容器寬度不足時面板換行到詳情下方。候選詳情不顯示面板。

### 訊息呈現

訊息區用 `flex-direction: column-reverse`，最新訊息在底部且初次渲染即位於底部，不需捲動程式。訊息以文字節點插入（`textContent`），不解析 HTML 或 Markdown。日期分隔依 `scheduler.timezone` 的日期判斷今天、昨天或 `M/D`。

### 輸入與送出

輸入框為 textarea，`field-sizing: content`、寬 100%、`min-block-size: 2lh`、`max-block-size: 8lh`（不支援時維持固定高度並內捲）。Enter（無 Shift）送出：`keydown` 先 `preventDefault()`，若 `event.isComposing || event.keyCode === 229` 則不送出（輸入法選字）；Shift+Enter 換行；另有 `<button type="submit">送出</button>`。空白內容不送出。送出時停用按鈕，202 後清空輸入框並顯示思考中；失敗（400／404／502／503）在面板內紅底顯示錯誤並保留輸入。

### 輪詢與思考中

面板開著時，`refreshShell` 週期一併呼叫 thread 接口（同一時間只有一個請求，前一個未完成則跳過）。思考中顯示條件：本頁送出後尚未看到比送出訊息更新的 `brain` 訊息，或接口回 `busy: true`。新訊息到達時，若使用者原本捲在底部（距底 ≤ 24px）維持在底部，否則不移動並在面板底部顯示 `有新訊息` 按鈕，按下捲到底。切換到其他項目或工具時停止讀取該建議。

### 草稿提議與差異

有 `proposal` 時在回覆草稿上方顯示提議區。差異以字元級 LCS 比較現行草稿與提議草稿，新增或替換的連續片段包成 `<mark class="draft-proposal-change">`；兩份草稿合計超過 4000 字時不計算差異、整段以提議文字顯示並註明 `內容較長，未標示改動處`。`採用新草稿` 呼叫 adopt，成功後回覆草稿更新為新文字、提議區消失、提示 `已採用新草稿`；`保留原本` 呼叫 discard。失敗在提議區紅底顯示錯誤。

### 已回答

`answers` 中的問題序號在對應問題後顯示 `✓ 已回答`，答案顯示於問題下方。

## Implementation Contract

**Behavior**：見 proposal「What Changes」與上列決策。

**Interface**

- 新檔 `src/static/js/inbox/thread.js`，於 `index.html` 在 `inbox/detail.js` 之後載入；全域函式 `renderAdviceThread(adviceId)`、`refreshAdviceThread()`、`stopAdviceThread()`。
- `detail.js` 的建議詳情呼叫上述函式並渲染提議區與已回答標示。

**Failure modes**：thread 讀取失敗時面板顯示 `無法載入討論` 與 `重試`；輪詢失敗保留畫面不清空。

**Acceptance criteria**

- `node scripts/test-control-panel.cjs`（route mock）：面板標頭與訊息數、日期分隔、左右排列與來源註記、空狀態、送出流程（POST body、清空、思考中、收到大腦訊息後消失）、Enter 送出與 Shift+Enter 換行、輸入法組字中按 Enter 不送出（以 `isComposing` 與 `keyCode 229` 模擬）、送出失敗保留輸入、捲在中間時新訊息不跳動並出現 `有新訊息`、提議區差異標示與採用／保留、超長草稿不標示差異、已回答標示、訊息含 `<b>` 以文字顯示、1440／1024／390 無文件層級水平溢位。
- 既有收件匣測試期望值不變。

**Scope boundaries**

- In：`src/static/` 討論面板與提議區、測試、文件。
- Out：任何 Rust、編輯訊息、手機返回。

## Risks / Trade-offs

- [輪詢延遲] → 大腦回答最多延遲一個輪詢週期才出現。
- [字元級差異在大段改寫時片段破碎] → 4000 字上限內可接受；超過則不標示。
