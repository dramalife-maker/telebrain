## Why

使用者回饋：總覽週列上方標題在今天顯示 `週一，11 月 16 日`（星期在前），選其他日時變成 `11 月 17 日，週二`（日期在前），順序不一致。週列每格皆為 `週二 17` 星期在前。

## What Changes

- `src/static/js/planning/overview.js` 的週列標題一律為 `週<星期>，<月> 月 <日> 日`，不論是否為今天。
- 選定日欄位標題（非今天時）由 `<月>/<日> 週<星期>` 改為 `週<星期> <月>/<日>`；今天仍為 `今天`。
- `scripts/test-control-panel.cjs` 新增測試：今天與選其他日時，標題皆以 `週` 開頭並符合上述格式；選其他日時欄位標題為 `週<星期> <月>/<日>`。

## Non-Goals (optional)

- 不改週列每格的文字、行事曆或其他頁面的日期格式。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: src/static/js/planning/overview.js、scripts/test-control-panel.cjs
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes
