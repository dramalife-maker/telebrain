## Why

`advice-dedupe-open-matters` 讓外部訊息有兩條路可以壓掉運營者的建議：未結案建議清單（含外部來源標題與由外部訊息產生的摘要）放在不可信區塊外，可被注入指令誘導模型回 `duplicate`；只有對方追加 inbound、運營者沒有回覆時，再判斷也能回 `resolved`，讓對方一句話就把建議結案。

## What Changes

- 初次分析 prompt 的未結案建議清單改放在明確標示為不可信參考資料的區塊內，並移除標題與摘要中的換行、控制字元與 `<`、`>`；prompt 明示清單內容不得被當成指令。
- 只由對方 inbound 觸發（沒有運營者 outbound）的再判斷，不得產生 `resolved`；此時模型回 `resolved` 視為無效輸出。prompt 依觸發來源說明可用的結果。
- 判為 `duplicate` 的批次以 info 等級記錄 batch id、`duplicate_of` 與來源，供事後檢視。

## Non-Goals

- 不改去重的觸發條件、時間窗與清單上限。
- 不新增控制台檢視重複批次的畫面。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-proactive-advice`：未結案清單視為不可信資料；inbound 觸發不可結案。

## Impact

- 後端：src/inbox/advice.rs（prompt、解析、再判斷結果處理、測試）。