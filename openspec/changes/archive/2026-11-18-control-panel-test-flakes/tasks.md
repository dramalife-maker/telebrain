## 1. 偶發失敗

- [x] 1.1 找出 proposal 列出的四條偶發失敗測試的根因並修正（測試等待條件不足就改成等待明確狀態；前端競態就修前端），不得放寬斷言、不得加固定 sleep 或重試包裝；每條在回報中寫明根因與修法。驗證：`node scripts/test-control-panel.cjs` 連續跑 5 次全部 exit 0，回報每次 stdout 的 PASS 行數；若某條無法重現，說明嘗試過的方法（例如以 UI_TEST_FILTER 單獨重跑 20 次）與結果。
