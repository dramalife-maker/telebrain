## Why

擁有者 2026-12-07 回報：有些建議擁有者認為已經結案，重新評估卻判成「卡片更新」。原因：
- 重新評估的 prompt 對 `resolved` 只有一句「同一件事已結束」，沒有判斷標準。
- prompt 沒說 `outbound` 是擁有者本人。
- 只有對方講話的那一輪一律不能結案，所以擁有者回覆後、對方下一輪才說「謝謝／OK」時無法結案。
- 擁有者答應「好，我處理」時沒有對應結果，只能硬判 update。

## What Changes

- 重新評估（話題群組與單則）的 prompt：
  - 說明 `outbound` 是擁有者本人、`inbound` 是對方。
  - 帶入今天日期（台灣時間）。
  - 列出判斷標準：擁有者已回答對方的問題或給了對方要的東西 → `resolved`；擁有者答應之後會做 → `todo`；擁有者回過之後對方只是道謝、OK、收到 → `resolved`；新訊息沒有新的待處理點 → `unchanged`；只有仍有待處理點才 `update`。
- 新增決定 `todo`（只在這一輪有擁有者新的 outbound 時可用）：附待辦標題與可選的到期日，系統建立待辦並連到這張建議（已轉待辦，待辦完成時照既有連動結案），主場話題通知一句。
- 放寬「只有對方講話不能結案」：卡片送出後擁有者在來源聊天與話題回覆過至少一次（自動代問不算），對方的收尾訊息可以判 `resolved`；擁有者從未回覆過則維持不能結案。

## Non-Goals

- 擁有者在別處處理（電話、其他聊天）的偵測。
- 初次分析的判斷規則。
- 待辦的類型、開始時間等其他欄位。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`：修改「Inbound-only re-evaluation cannot resolve」；新增「Re-evaluation states when a matter is closed」「Owner commitment becomes a todo」。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code:
  - Prompt 與解析：domain/inbox/advice_group.go、domain/inbox/advice_reeval.go
  - 重新評估服務：services/inbox/advice_reeval.go（是否允許 resolved、todo 決定的處理）
  - 擁有者是否回覆過：沿用 services/inbox/autoask.go `chatSignals` 的判斷方式
  - 建立待辦：application/todo/command/create_todo.go、建議的 `SetTodoRef`
- 測試與文件：contract-tests、CHANGELOG.md