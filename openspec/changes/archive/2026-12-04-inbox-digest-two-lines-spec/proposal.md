## Why

`settings-search-digest-lines`（no-spec，已提交 c7f1c57a）把收件匣摘要時間改成兩行，但主規格 `inbox-console` 仍寫成一行「上次摘要 <time> · 下一次 <time>」。這份只補規格，讓主規格與實作一致。

## What Changes

- `inbox-console`「Inbox list」的摘要時間改為兩行：「上次摘要 <time>」一行、「下一次 <time>」一行，時間為 null 的那行不顯示。

## Non-Goals

- 不改任何程式；實作已在 `settings-search-digest-lines`。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-console`: 「Inbox list」摘要時間由一行改為兩行。

## Impact

- Affected specs: inbox-console
- Affected code: 無（實作見 settings-search-digest-lines，commit c7f1c57a）

