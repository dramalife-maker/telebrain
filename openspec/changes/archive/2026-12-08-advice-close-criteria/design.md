## Context

- 重新評估 prompt：`BuildGroupReevalPrompt`（domain/inbox/advice_group.go:50）與 `BuildReevalPrompt`（domain/inbox/advice_reeval.go:37），用 `allowResolved` 決定是否列出 `resolved`；目前 `allowResolved` 只看這一輪有沒有比 watermark 新的擁有者 outbound。
- 解析：`ParseGroupReevalOutput`、`ParseReevalOutput`；不允許時回 `resolved` 算失敗。
- 套用：services/inbox/advice_reeval.go，database/repository/inbox_advice.go 一個交易寫入。
- 建議轉待辦後 `todo_ref` 有值，列在「已轉待辦」；待辦完成或取消時建議以 `resolved_by='todo'` 結案（database/repository/inbox_advice_todo.go）。
- 擁有者發言判斷：services/inbox/autoask.go `chatSignals` 從擷取的聊天紀錄找擁有者以本人身分的最後發言，自動代問的訊息不擷取。

## Decisions

- **允許的決定分三級**（由服務在呼叫前算好，寫進 prompt，解析時同樣檢查）：
  - 這一輪有比 watermark 新的擁有者 outbound：`unchanged`、`update`、`resolved`、`todo`（單則另有 `separate`；單則重新評估也新增 `unchanged`，以 `CommitReevalUnchanged` 只推進 watermark）。
  - 沒有新的擁有者 outbound，但建議送出（`sent_at`）後擁有者在來源聊天與話題以本人身分發言過：`unchanged`、`update`、`resolved`，且 prompt 說明此時 `resolved` 只用於對方的收尾（道謝、OK、收到）。
  - 其他：維持現狀（不列 `resolved`、`todo`）。
  - 群組重新評估以「每個成員」各自判斷第二級；不符合的成員回 `resolved` 算無效輸出，照既有失敗處理。
- **prompt 共同新增**：
  - 行格式說明：`outbound` 是擁有者本人（建議的對象），`inbound` 是對方。
  - `Today is YYYY-MM-DD (Asia/Taipei).`
  - 判斷標準（照 proposal 的五條，只列該等級可用決定的那幾條），並說明遇到只是確認、寒暄、時間安排而沒有新待處理點時用 `unchanged`。
- **`todo` 決定**：
  - JSON：`{"advice_id": n, "decision": "todo", "todo": {"title": "...", "due_date": "YYYY-MM-DD" 或 null}}`；單則版同樣用 `todo` 欄位。
  - 驗證：title 去空白後 1–100 字；due_date 為 null 或合法日期；其他結果欄位必須為空（同 resolved）。
  - 套用：在重新評估的交易提交之後，對每個 `todo` 成員：仍未結案、未略過、`todo_ref` 為空時，呼叫 `CreateTodo`（Title、DueAt 為 10 字元日期或 nil、Source 為建議來源 `Source.AdviceID`，同一交易寫入 `todo_ref`）；卡片內容不變，kind 照 `SetTodoRef` 既有行為。已有 `todo_ref` 的當成 `unchanged`。
  - 建立待辦失敗：記 log（不含內容），卡片不變，不重試。
  - 成功後在主場話題回覆該建議的通知：`建議 #id 已轉待辦 #ref：<title>`。
- watermark 推進與既有 `unchanged`／`update`／`resolved` 的寫入不變。

## Implementation Contract

- **行為**：見 spec delta。
- **驗收**：
  - domain 測試：兩種 prompt 都含 outbound 說明、今天日期、判斷標準；三級允許決定的文字；`todo` 的解析與驗證（含不允許時回 todo／resolved 被拒）。
  - 服務測試（假 agent、暫存 DB）：「Owner answer closes the matter」「Counterpart thanks after an owner reply closes the matter」「Counterpart cannot close a matter the owner never answered」「Owner commitment becomes a todo」「Commitment on an Advice already in todos changes nothing」。
  - 契約測試（`GOWORK=off`）。
- **範圍**：只動重新評估；初次分析不變。