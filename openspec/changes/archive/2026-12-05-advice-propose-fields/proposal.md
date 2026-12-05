## Why

建議討論時助理只能提議新草稿和標記已回答，改不了摘要、已知事實、下一步、待釐清問題；討論得出的結論無法反映到建議上。擁有者希望助理能依討論更新這些欄位，並維持「先提議、擁有者採用」的流程。

## What Changes

- `inbox_advice_propose` 新增可選欄位 `summary`、`facts`、`next_step`、`questions`；沒帶的欄位維持原樣。
- 同一次提議不可同時帶 `questions` 與 `answers`；採用新問題清單時清除舊的已回答紀錄，已回答的內容由助理寫進事實。
- 採用時只寫入提議帶的欄位，其餘保留目前內容（可能已被重新評估更新）；採用後的內容就是之後重新評估的基礎。
- 提議記下提出時建議內容的指紋；之後內容被重新評估改過，控制台標示「建議已有新進展，這份提議是在更新前提出的」。
- 控制台提議區只列有變動的欄位、原本與新的對照，按鈕改為「採用提議」「保留原本」。
- 採用後原 Telegram 建議通知原地改為新內容，不另發訊息。
- 討論說明加入何時提議這些欄位、一次送整份最新內容、成功前不得宣稱已更新。

## Non-Goals

- 不讓助理直接改寫建議內容（仍需採用）。
- 不改資料庫結構（提議與內容都存在既有 JSON 欄位）。
- 不做逐欄採用。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-advice-thread`: 「Brain proposes drafts and answers」擴充欄位與採用規則；「Discussion note explains how to propose a draft」加入新欄位使用時機。
- `inbox-console`: 「Adopt a proposed draft」改為多欄位對照與「採用提議」。

## Impact

- Affected specs: inbox-advice-thread, inbox-console
- Affected code: services/mcp/advice_tools.go, services/mcp/server.go, application/inbox/command/advice_thread.go, domain/inbox/advice_discussion.go, domain/inbox（提議與內容結構）, services/inbox（Telegram 通知原地更新）, controllers 與 API 回傳的 proposal 欄位, views/js/inbox/detail.js, views/css/pages.css, scripts/test-views.cjs, contract-tests/inbox_advice_thread_test.go, AGENTS.md, CHANGELOG.md

