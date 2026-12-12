## Why

控制台會把回覆草稿裡的 `[請填入…]` 標成要自己填的空格，手動送出與自動詢問也會擋下還有空格的草稿，但會寫草稿的 prompt 從沒告訴模型要這樣寫。模型不知道日期、數字或價格時，可能自己編一個看起來合理的值。擁有者 2026-12-12 決定補上這條規則。

## What Changes

- 初次分析、單則重新評估、話題群組重新評估的 prompt 加一句：`reply_draft` 裡訊息沒給的資訊（日期、時間、數字、價格、名稱、連結）不要猜，寫成 `[請填入日期]` 這樣的空格；空格以 `[請填入` 開頭、裡面沒有 `]`。
- 討論附註加同樣的中文規則，涵蓋來源訊息和討論都沒給的資訊。

## Non-Goals

- 不改草稿的語言規則、JSON 格式、送出或自動詢問的判斷。
- 不改 `inbox_advice_propose` 的工具說明。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`：修改「Explicit Advice language and evidence boundaries」。
- `inbox-advice-thread`：修改「Discussion note explains how to propose a draft」。

## Impact

- Affected specs: inbox-proactive-advice, inbox-advice-thread
- Affected code: domain/inbox（advice_analysis.go、advice_reeval.go、advice_group.go、advice_discussion.go）
- 測試：domain/inbox
