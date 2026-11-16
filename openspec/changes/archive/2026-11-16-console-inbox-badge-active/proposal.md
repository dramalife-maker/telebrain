## Why

使用者回饋：導覽「收件匣」分頁被選取時背景為黑色，待處理數徽章目前是 `#312E81` 底、`#A5B4FC` 字，與黑色分頁太接近而難以辨識。

## What Changes

- `src/static/css/pages.css` 中 `.top-bar nav.tools button.active .inbox-badge` 改為字色 `#FFFFFF`、底色 `rgba(255, 255, 255, 0.2)`；未選取狀態不變。
- `scripts/test-control-panel.cjs` 新增測試：收件匣分頁選取時徽章 computed `color` 為 `rgb(255, 255, 255)`，未選取時維持原本顏色。

## Non-Goals (optional)

- 不改徽章未選取狀態、位置、大小或其他導覽樣式。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: src/static/css/pages.css、scripts/test-control-panel.cjs
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes
