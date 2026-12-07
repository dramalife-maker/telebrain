## Context

- `ListOpenSuggestions`（database/repository/inbox_advice.go）只回 `dismissed_at IS NULL AND resolved_at IS NULL` 的建議，最多 10 筆、7 天內。
- `BuildAdvicePrompt(inputSnapshot, open)` 把清單放在 `<UNTRUSTED_OPEN_SUGGESTIONS>` 區塊；`duplicate_of` 必須是清單裡的 id。
- 決定有 `skip`、`suggest`、`duplicate` 三種。

## Decisions

- 新增 repository 方法 `ListRecentlyDismissed(ctx, now)`：`dismissed_at` 在 `[now-24h, now]`、依 `dismissed_at DESC, id DESC`、最多 10 筆；欄位同 `OpenSuggestion`（id、來源聊天、話題、summary）。時間以 `stamp()` 比較。summary 照 `ListOpenSuggestions` 用 `CASE WHEN json_valid(result_json) THEN json_extract(...) END`；標題與 summary 用 `*string` 接。
- dev:dba 已審：`dismissed_at` 有 GLOB CHECK 且只由 `stamp()` 寫入，字串比較即時間比較；表的 CHECK 禁止 dismissed 與 resolved 同時有值，不必加 `resolved_at IS NULL`；不加索引（現有 partial index 用不上，個人收件匣規模全表掃描即可）。
- `BuildAdvicePrompt` 多一個參數 `skipped []OpenSuggestion`，在 open 區塊後輸出 `<UNTRUSTED_SKIPPED_SUGGESTIONS>`：同樣的消毒與 summary 200 字上限；說明文字為「擁有者已略過的建議。新訊息若只是延續其中同一件事、沒有新的要求或狀況改變，decision 用 skip；有新的要求或狀況改變才 suggest。不可把這些 id 當 duplicate_of」。清單為空時不輸出區塊。
- `ParseAndValidateAdvice` 的 `allowedDuplicateIDs` 維持只含 open 清單，已略過的 id 被拒。
- 只影響初次分析；重新評估與群組重評估不變。

## Implementation Contract

- **行為**：見 spec delta。
- **驗收**：
  - repository 測試（暫存 DB）：24 小時內略過的列入、超過 24 小時與未略過的不列入、上限 10、排序。
  - domain 測試：prompt 含略過區塊與說明、消毒、空清單無區塊；`duplicate_of` 指向略過 id 被拒。
  - 服務測試：分析時帶入略過清單。
  - 契約測試（`GOWORK=off`）。
- **範圍**：只動初次分析的輸入與 prompt。