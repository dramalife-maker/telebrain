## Why

`scripts/test-control-panel.cjs` 有幾條測試在乾淨的工作樹上會偶發失敗，每次驗收都要重跑，也讓真正的回歸難以判斷。

## What Changes

- 找出並修正以下偶發失敗的根因：
  - `setup spinner animates only without reduced motion and the page fits narrow widths`：`#setup-step-1` 的 boundingBox 偶爾為 null。
  - planning 相關測試中 `scrollIntoView` 時元素已離開 DOM（約在 cjs 2461 行附近的 check）。
  - `calendar type filter: toggles hide type ...`：切到總覽時清單尚未載入。
  - `page states: indicator does not spin quickly under prefers-reduced-motion`：`#view-schedule progress` 等待逾時（2026-11-17 已修過一次載入競態，若仍會發生需再查）。
- 根因若在測試（等待條件不足、操作搶在畫面重繪前），改用等待明確狀態的寫法；根因若在前端程式（例如重新渲染時元素被替換、競態），修前端程式。
- 不放寬斷言、不加固定秒數的 sleep、不加重試包裝來掩蓋失敗。

## Non-Goals

- 不改測試要驗證的行為或期望值。
- 不重構整個測試腳本。

## Impact

- Affected specs: none
- Affected code: scripts/test-control-panel.cjs，必要時 src/static/js/ 下對應的前端檔案。