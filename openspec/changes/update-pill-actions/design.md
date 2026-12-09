## Context

- 膠囊點擊：views/js/shell/nav.js:32-36 一律 `showTool('settings','updates')`。
- 膠囊文字：views/js/shell/status.js:81-87（available／downloading／ready）；下載中每秒輪詢。
- 設定頁動作：views/js/settings/updates.js:15（`updateRequest`）、:127-128（download／restart）。

## Decisions

- 點擊依 `updatePillState` 分流：
  - `available`：`POST /settings/api/update/download`，成功後以回應 `renderUpdatePill`（進入 downloading 輪詢）。
  - `downloading`：不做事；按鈕 `aria-disabled` 不設（保持可聚焦），tooltip「下載中，完成後按一下重新啟動」。
  - `ready`：`POST /settings/api/update/restart`；送出前把膠囊改成「重新啟動中…」並 `disabled`；之後交給既有的斷線／重連流程。
- 請求函式與設定頁共用（把 `updateRequest` 移到 shell 共用處，或 shell 端自備同樣的 fetch，帶相同 header）。
- 請求進行中再按忽略（防連點）。
- 失敗：膠囊文字「更新失敗」、tooltip 為錯誤訊息，3 秒後重新 `refreshUpdatePill()`。
- 設定頁若開著，動作後呼叫 `refreshStatus()` 讓兩邊同步（沿用 runUpdateAction 的做法）。
- 精靈進行中仍停用（`lockShellNavigation` 不變）。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：`scripts/test-views.cjs` 以假 API 涵蓋三種狀態的點擊（不換頁、呼叫對的端點、文字變化）、失敗回復、連點只送一次。