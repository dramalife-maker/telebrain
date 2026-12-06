## Context

- `GET /api/inbox` 每則建議帶 `memories: [{id, display_title}]`（`memories.source_advice_id` 反查）。
- 桌面記憶草稿卡在 `views/js/inbox/memo.js`／`detail.js`。手機版在 `views/mini/inbox.js`。
- 完整記憶欄位可從 `GET /api/memories`（手機 `/mini/api/memories`，白名單內）取得。
- 原型：`dist/proto/memo-saved.html`。

## Decisions

### 顯示規則

- `advice.memories` 為空：照現行（草稿卡、按鈕列依類型有「記下來」）。
- `advice.memories` 非空：
  - 依 id 由小到大，每筆一張綠色「已記下」卡（`--ok` 色系，圖示勾勾）。
  - 卡片內容：
    - 標題列：「✓ 已記下 #id」。桌面版右邊另有連結「在情境頁查看」，開情境頁並捲到該記憶。
    - 顯示標題、內容、標籤小標籤、有效期小標籤（「永久」或日期，已過期標「已過期」）。
  - 卡片資料取自記憶 API。找不到該 id（已被刪除）時，綠卡只顯示「已記下 #id（這筆記憶已刪除）」。
  - 紫色草稿卡不顯示；按鈕列移除「記下來」（知會卡主按鈕改為「加入待辦」；知會卡記下時本來就會被略過，所以實際上多半是待辦卡）。
  - 最後一張綠卡右下：淡色文字按鈕「＋ 再記一筆」。按下展開紫色表單，標題、標籤、內容、有效期以 memo 草稿預填，沒有草稿時用摘要；表單有「記下來」「取消」。送出成功後收起表單、多一張綠卡。
- 相似記憶（新增／取代單選）排除 `advice.memories` 裡的 id。

### 資料載入

- 打開有 `memories` 的建議詳情時，抓一次記憶列表，並在記憶 API 快取中重用（桌面已有 `contextStore.memories` 時直接用）。
- 送出新記憶後重抓列表並重畫。

### 手機版

規則相同，差別：

- 不放「在情境頁查看」連結。
- 「再記一筆」打開既有的記憶草稿編輯面板（bottom sheet）。
- 底部按鈕列移除「記下來」。

## Implementation Contract

- **行為**：
  - 桌面：見 `inbox-console`「Advice memo draft and save」的修改。
  - 手機：見 `mini-app-ui` spec 更新後的文字。
- **介面／資料**：不改後端。
- **驗收**：`scripts/test-views.cjs` 與 `scripts/test-mini.cjs` 涵蓋：
  - 已記下卡顯示實際內容
  - 草稿卡與「記下來」消失
  - 再記一筆送出後多一張卡
  - 相似清單排除自己存的記憶
  - 記憶已刪除時的顯示
- **範圍**：只有前端。

## Risks / Trade-offs

- [記憶列表多一次請求] → 數百筆，快取重用；只在有 `memories` 的建議才抓。
