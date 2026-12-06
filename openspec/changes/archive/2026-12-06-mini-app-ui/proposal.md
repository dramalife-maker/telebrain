## Why

`mini-app-gateway` 提供 Mini App 的獨立伺服器與白名單 API，這份做手機畫面本身。擁有者 2026-12-06 確認原型 `dist/proto/miniapp.html`：底部三個頁籤（行事曆、待辦、收件匣），配色跟 Telegram 主題。擁有者也希望共用元件與桌面版共用，決定只共用邏輯，畫面另寫。

## What Changes

- 新增 `views/js/shared/`：把桌面版可共用的純邏輯搬過去，桌面與手機都載入，桌面行為不變。範圍是台灣時區與日期格式化、月曆週數計算、待辦資料暫存（todo store）、圖示、草稿差異比對、記憶草稿驗證。
- 新增 `views/mini/`，包含 index.html、CSS、JS：
  - 載入 Telegram WebApp 腳本，用 initData 換通行證，快到期時自動續期；8 小時上限到了就顯示「請關閉後重新打開」。
  - 配色用 Telegram 主題變數，並跟著主題切換。
  - **行事曆**：月與週切換，有行程的日子顯示小點，點日期在下方列出當天行程。
  - **待辦**：分成今天、本週、之後、已完成；點圓圈完成；點列在下方面板編輯（標題、到期、類型、備註），可取消；右下 ＋ 新增。
  - **收件匣**：分成待處理與已轉待辦。詳情頁有卡片內容、記憶草稿（可編輯、新增／取代）、相關、知會／待辦切換。底部固定按鈕列：討論、記下來／加入待辦、略過。
  - **建議討論**：在下方面板聊天，打開時輪詢討論串，可採用或保留提議，可用 `/reset`。
  - 圖片用帶通行證的 fetch 轉成 `blob:` 顯示。
  - 操作後與頁面回到前景時重抓資料，不用即時推播。
  - 使用 Telegram 的 BackButton 與觸覺回饋。

## Non-Goals

- 設定、Agent、排程、記憶管理、情境頁的手機版。
- 即時推播。
- 改桌面版畫面。

## Capabilities

### New Capabilities

- `mini-app-ui`：手機 Mini App 的畫面與互動。

### Modified Capabilities

(none)

## Impact

- Affected specs: mini-app-ui (new)
- Affected code: views/js/shared/（新）, views/mini/（新）, views/index.html（改載入共用檔）, 桌面版被搬出邏輯的 JS 檔, docs/design/frontend.md, scripts/test-views.cjs（或新增手機版測試腳本）, AGENTS.md, CHANGELOG.md
