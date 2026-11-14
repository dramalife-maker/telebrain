## Why

`inbox-http-api` 提供了收件匣的讀取與處理接口，但控制台還沒有收件匣頁，導覽也沒有收件匣項目與待處理數。`docs/design/console.md` 定案收件匣為「清單 → 詳情」：待確認候選、建議、已過期（收合、不計入待處理）。

## What Changes

- 導覽新增「收件匣」（位於行事曆與排程之間），旁邊顯示待處理數徽章，隨全站輪詢更新；0 或收件匣未啟用時不顯示。
- 新增收件匣頁（`?view=inbox&section=candidate-<id>|advice-<id>`）：
  - 左欄：上次／下次摘要時間；「待確認」與「建議」兩組清單；「已過期」以原生 `<details>` 收合，標示「不計入待處理」。
  - 候選詳情：來源、訊息原文、`加入待辦`（處理中顯示轉圈與說明文字）與 `略過`。
  - 建議詳情：`建議 #<id>`＋來源 → 摘要 →（事實）→ 下一步建議 → 待釐清問題 → 回覆草稿；草稿中的 `[請填入…]` 以黃底虛線標示並統計數量；`複製草稿` 與 `略過`。
  - 略過後底部提示「已略過「X」」與 `復原`，沿用總覽的復原提示元件。
  - 全部處理完時顯示「都處理完了」與下次摘要時間。
- 收件匣未啟用（`enabled: false`）時顯示說明並連到設定 › 收件匣規則。

## Non-Goals (optional)

- 建議討論面板（`inbox-advice-thread`）。
- 總覽右側欄的收件匣入口。
- 手機版的點進去／返回操作。
- 任何後端修改。

## Capabilities

### New Capabilities

- `inbox-console`: 控制台收件匣頁的清單、詳情、處理動作、復原與網址選定。

### Modified Capabilities

- `control-console-shell`: 導覽新增收件匣項目與待處理數徽章。

## Impact

- Affected specs: `inbox-console`（新）、`control-console-shell`
- Affected code:
  - New: src/static/js/inbox/list.js、src/static/js/inbox/detail.js
  - Modified: src/static/index.html（導覽項目、收件匣面板）、src/static/css/pages.css
  - Modified: src/static/js/shell/url.js、src/static/js/shell/nav.js、src/static/js/shell/status.js（待處理數徽章）
  - Modified: src/static/js/planning/todos.js（復原提示改為可共用並在焦點位於提示內時暫停倒數）
  - Modified: scripts/test-control-panel.cjs
  - Modified: docs/design/frontend.md、docs/design/implementation-gap.md
- 前置：須在 `inbox-http-api` 封存後實作。
