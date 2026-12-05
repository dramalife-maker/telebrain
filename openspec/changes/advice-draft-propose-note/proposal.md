## Problem

擁有者在建議 #184 的討論裡說「更新草稿」，助理回覆了一段新草稿文字，但建議本身的回覆草稿沒有變，控制台也沒有出現「採用新草稿」的提議。#184 討論紀錄的 `proposal` 為 null，`reply_draft` 仍是舊內容。

## Root Cause

建議討論每一輪送給助理的外部參考說明（`domain/inbox/advice_discussion.go` 的 `DiscussionNote`）只交代了略過要呼叫 `inbox_advice_dismiss`，沒有交代改草稿或回答待釐清問題時要呼叫 `inbox_advice_propose`。助理不知道有這個工具可用，只把新草稿寫在回覆文字裡。

## Proposed Solution

在 `DiscussionNote` 的結尾規則加一句：使用者要求修改或更新回覆草稿、或回答了待釐清問題時，必須呼叫 `inbox_advice_propose`（帶入該建議編號，草稿放 `reply_draft`、回答放 `answers`）；未成功呼叫前不得說草稿已更新；成功後告訴使用者新草稿已提議、可在控制台按「採用新草稿」。這讓助理在每一輪都知道正確工具，從根本修正。

## Non-Goals

- 不讓助理自動採用草稿（仍需使用者在控制台按採用，或明確要求時呼叫 `inbox_advice_adopt_draft`）。
- 不改既有 #184 的資料。

## Success Criteria

- 討論說明同時寫出 `inbox_advice_propose` 與「未成功呼叫前不得說草稿已更新」。
- 單元測試與契約測試斷言說明文字包含上述規則與建議編號。

## Impact

- Affected specs: inbox-advice-thread
- Affected code:
  - Modified: domain/inbox/advice_discussion.go, domain/inbox 對應測試, contract-tests/inbox_advice_thread_test.go（若斷言說明文字）, CHANGELOG.md
  - New: (none)
  - Removed: (none)

