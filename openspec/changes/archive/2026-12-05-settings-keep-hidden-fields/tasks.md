## 1. 修正

- [x] 1.1 落實 `settings-web-ui`「Saving keeps settings without a field」：`views/js/settings/form.js` 的 `collect()` 以 `savedConfig` 深複製為底，再覆蓋畫面欄位值；精簡模式（simpleMode）與既有覆寫邏輯維持原結果。驗證：先寫失敗的 `scripts/test-views.cjs` 情境「Hidden setting keeps its value」（送出內容缺 `doc_download_retention_hours` 而失敗），修正後轉綠；既有設定儲存情境全部通過。
- [x] 1.2 [after: 1.1] `CHANGELOG.md` Unreleased 一句白話（Fixed）；`scripts/test-views.cjs` 全部通過。

## 2. 擁有者驗收

- [x] 2.1 [after: 1.2] 擁有者在設定頁只改收件匣頁籤開關並儲存，不出現「待套用」。（擁有者同意免實測 2026-12-05（未遇到情境））

