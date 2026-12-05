## Problem

在設定頁按「儲存並套用」或「套用」後，頁面頂端出現「設定已交付套用，服務正在重新連線。請查看狀態確認結果。」與「重新連線查看狀態」提示，服務重啟完成後這兩則提示一直留著，直到再做下一次儲存或套用。

## Root Cause

`views/js/settings/actions.js` 的 `runSettingsAction` 在送出套用後呼叫 `showBanner('info', …)` 與 `showReconnect()`，但沒有任何地方在服務恢復後清除：`clearBanner()` 與隱藏 `#reconnect-notice` 只在下一次 `runSettingsAction` 開頭執行。`views/js/shell/status.js` 收到狀態恢復時只更新 `pendingApply`，不處理這兩則提示。

## Proposed Solution

記住「套用已送出、等待恢復」的狀態；狀態輪詢或即時事件回報服務回到 `running`、`startup_complete` 為 true 且 `settings_pending_apply` 為 false 時，清除該套用提示與重新連線提示，並短暫顯示「設定已套用」約 4 秒後自動消失。若服務回到 `setup` 或回報錯誤，改顯示錯誤提示，不顯示「已套用」。只清除這次套用產生的提示，不清掉之後出現的其他提示。

## Non-Goals

- 不改套用流程與重啟機制。
- 不改其他頁面的提示。

## Success Criteria

- 套用後服務恢復，套用提示與重新連線提示自動消失，出現「設定已套用」並在約 4 秒後消失。
- 服務恢復失敗時顯示錯誤，不顯示「已套用」。
- 恢復前若使用者又觸發其他提示，該提示不被清掉。

## Impact

- Affected specs: settings-web-ui
- Affected code:
  - Modified: views/js/settings/actions.js, views/js/shell/status.js, views/js/core/banner.js, scripts/test-views.cjs, CHANGELOG.md
  - New: (none)
  - Removed: (none)

