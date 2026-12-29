## Why

擁有者 2026-12-29 要求跟 AI agent 對話的輸入框改成參考圖的樣子：一條圓角長條，一行時文字與送出鈕在同一列，換行後文字往上長、按鈕移到最下面一列。現在四個對話輸入框各寫一份：工作室兩個是上下兩層、要手動拉高；收件匣建議討論固定兩行；Mini App 建議討論是單行 `<input>`，不能換行，Enter 也沒有擋注音選字。

## What Changes

- 新增共用的對話輸入框：`views/js/shared/` 一支 JS，處理自動長高、一行／多行兩種排版、Enter 送出與 Shift+Enter 換行（選字中的 Enter 不送）；控制台 `pages.css` 與 Mini App `mini.css` 各有同名的一組樣式。
- 套用到四個輸入框：工作室跟 PM 說（`#studio-compose`）、任務頁跟 worker 說（`#studio-task-compose`，含停止鈕）、收件匣建議討論（`views/js/inbox/thread.js`，含指令選單）、Mini App 建議討論（`views/mini/thread.js`，`<input>` 改 `<textarea>`）。
- 送出鈕統一成圓角方形、accent 底色、只有圖示（`#i-send`）。
- `docs/design/frontend.md` 共用元件表加一列。

## 我先定的做法

- 長高上限：控制台 40vh、800px 以下與 Mini App 25vh，超過在框內捲動；不能手動拉。
- Mini App 也是 Enter 送出、Shift+Enter 換行，跟現在一樣用 Enter 送出。
- 錯誤訊息與提示行照舊放在輸入框上方或下方，不放進長條裡。

## Non-Goals

- 「+」附檔與麥克風語音輸入：擁有者決定先不做。
- 不是跟 AI 對話的輸入框：收件匣代發、Mini App 工作室決定的「或自己寫」、設定與排程的大文字框。
- 送出後的行為、API、指令選單內容：不變。

## Capabilities

### New Capabilities

- `agent-chat-composer`：跟 AI agent 對話的輸入框共用一個元件，外觀與鍵盤行為一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: agent-chat-composer（新）
- Affected code: `views/js/shared/`（新檔）、`views/index.html`、`views/mini/index.html`、`views/js/studios/studios.js`、`views/js/inbox/thread.js`、`views/mini/thread.js`、`views/css/pages.css`、`views/mini/mini.css`、`docs/design/frontend.md`、`scripts/test-views.cjs`、`scripts/test-mini.cjs`
