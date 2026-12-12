## Context

- `AcceptAdvice.Handle`（application/inbox/command/advice.go:60-103）：取建議最新的對方訊息 → 找／建 candidate → `AddCandidate.Handle` → `sink.Add(ctx, record, inbox.TodoContent(...))`（application/inbox/command/actions.go:34-66）。
- `TodoContent`（domain/inbox/confirm.go:105-117）為 `[inbox]` 多行格式，含 `id: <chat>:<thread>:<msg>` 標記；`TodoTitle` 取內文第一行（confirm.go:120）。
- 建議 AI 結果在 `ResultJSON`：title、summary、next_step、questions（domain/inbox/advice_analysis.go）。

## Decisions

- 新增 domain 函式組出建議待辦內文：

```
摘要
<summary>

下一步
<next_step>

待釐清
- <question 1>
- <question 2>

---
原始訊息
<TodoContent(record, …) 的完整輸出>
```

  - 段落間空一行；summary／next_step 為空時該段省略；questions 為空或全部空白時省略「待釐清」段。
  - 不放已知事實（facts）。
- 標題＝建議 AI 標題（trim）；空白時退回 `TodoTitle(TodoContent(...))`。建議沒有可讀的 AI 結果時，標題與內文都退回現行格式。
- `AddCandidate` 增加可帶入標題與內文的入口（例如 `HandleWith(ctx, id, title, content)`），`AcceptAdvice` 使用它；摘要報告的確認路徑仍用現行入口，行為不變。
- sink 需支援明確標題；若現行 sink 只從內文推標題，改為優先用傳入的標題。
- 「已加入過」（ErrAlreadyProcessed 走 adopt）與「已連待辦」的路徑不建立新待辦，不受影響。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - domain 單元測試：完整三段＋原始訊息；摘要空、下一步空、待釐清空時各段省略；原始訊息區含 `id:` 行。
  - application 測試：建議加入待辦時標題＝AI 標題、內文＝新格式；無 AI 結果退回舊格式；摘要報告 candidate accept 仍為舊格式。
  - 契約測試（`GOWORK=off`）advice accept 相關案例更新。