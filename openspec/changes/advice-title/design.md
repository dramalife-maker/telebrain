## Context

- 結果存在 `inbox_advice_batches.result_json`；`title` 放進同一份 JSON，不需要 migration。
- 現在各處標題用 `summary`：views/js/inbox/list.js:277,292,331,367、detail.js:12,748,946、memo.js:414、views/js/shared/advice-memo.js:16、views/mini/inbox.js:124,212,455；Telegram 通知 domain/inbox/advice_format.go。
- 重新評估套用時 kind 與 memo 保留原值（database/repository/inbox_advice.go:497-499 一帶）。

## Decisions

- `AdviceAnalysisResult.Title string \`json:"title,omitempty"\``。
- 初次分析 prompt：JSON 範例加 `"title": "short phrase naming the matter, at most 20 characters"`，規則寫明 suggest 必填、繁體中文、名詞短語、不要句號。skip、duplicate 的 title 必須為空。
- 驗證：suggest 缺 title 或空白 → 失敗（走既有重試）；超過 20 字 → 截成 20 字並 log 警告。
- 重新評估：
  - prompt 的 update 說明加「title：沿用目前標題，除非事情已經轉成另一件；要改時 1–20 字」。
  - 套用時新 title 空白就保留原 title；原本也沒有就留空（顯示時以 summary 代替）。
  - 截斷規則同初次分析。
- 提案：`inbox_advice_propose` 新增可選 `title`，驗證同上，納入提案 fingerprint；採用時寫回。
- 顯示標題 `DisplayTitle = title，空白時用 summary`：
  - API（list 與 detail）新增 `title` 欄位，已套用此規則。
  - 前端各處改用 `title`；詳細頁標題用 title，內文仍顯示 summary。
  - Telegram 通知：第一行 `💡 [Inbox 建議 #id] <title>`，`摘要：` 照舊。
  - 記憶草稿預設標題用 title。
- 開放建議清單與略過清單（給分析的參考）仍用 summary。

## Implementation Contract

- **行為**：見 spec delta。
- **驗收**：
  - domain 測試：title 必填、截斷、skip／duplicate 不得有 title；重新評估空白沿用；提案帶 title。
  - repository／服務測試（暫存 DB）：update 沒給 title 時保留原標題。
  - API 測試：舊資料沒有 title 時回 summary。
  - 畫面測試：`scripts/test-views.cjs`、`scripts/test-mini.cjs` 清單與詳細頁顯示 title、內文顯示 summary。
  - Telegram 格式測試：第一行帶標題。
  - 契約測試（`GOWORK=off`）。