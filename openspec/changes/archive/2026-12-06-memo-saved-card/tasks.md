## 1. 桌面版

- [x] 1.1 落實 `inbox-console`「Advice memo draft and save」的修改（design「顯示規則」「資料載入」），版面照 `dist/proto/memo-saved.html` 右側。驗證：`scripts/test-views.cjs` 涵蓋「Saved action Advice shows the stored memory」「Saving another memory adds a card」「Deleted saved memory」、相似清單排除自己存的記憶；既有記憶草稿情境（「Informational memo is saved in one press」等）照舊通過。

## 2. 手機版

- [x] 2.1 依 design「手機版」修改 `views/mini/`，並把 `openspec/changes/mini-app-ui/specs/mini-app-ui/spec.md`「Mini App inbox tab」的需求文字補上同樣的已記下規則（不放情境頁連結），新增一個 Scenario「Saved memory replaces the draft on the phone」。驗證：`scripts/test-mini.cjs` 涵蓋該情境與再記一筆。

## 3. 整體驗證

- [x] 3.1 [after: 1.1, 2.1] `CHANGELOG.md` Fixed 一句白話（例：建議記下後改顯示已存的記憶，不再出現看似沒存的草稿）；`make build`、`make test`、`make linter` 通過，兩套畫面測試全綠。

## 4. 擁有者驗收

- [x] 4.1 [after: 3.1] 擁有者重新打開已記下過的待辦卡（桌面與手機），看到綠色已記下卡、沒有草稿與「記下來」；按「再記一筆」可再記。（擁有者已驗收 2026-12-06（手機已實測；桌面版擁有者同意免實測，有問題再回報））
