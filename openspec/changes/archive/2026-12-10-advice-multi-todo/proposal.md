## Why

擁有者 2026-12-09 要求 `mytodo_update` 能改 `advice_id`，並指出一張建議卡可能拆成多筆待辦。現況（database/repository/inbox_advice_todo.go）一張卡只記一個 `todo_ref`，已有待辦的卡不再接受第二筆；待辦完成或取消就結案卡片。

## What Changes

- 建議與待辦改成一對多：一張卡可連多筆待辦，一筆待辦最多連一張卡。
- 卡片狀態：
  - 至少連著一筆待辦 → 列在「已轉待辦」。
  - 連著的待辦全部完成或取消 → 卡片以 `resolved_by='todo'` 結案。
  - 已因待辦結案的卡，任一連著的待辦重新打開或新連上一筆未完成的待辦 → 卡片重新打開。
  - 解除最後一筆連結 → 卡片回到待處理（若因待辦結案則重新打開）。
- `mytodo_add` 帶 `advice_id` 時，即使該卡已連其他待辦也照樣連上（不擋）。
- `mytodo_update` 新增 `advice_id`：整數＝改連到該卡；空字串＝解除連結；省略＝不改。連結時不擋卡片已連其他待辦；卡片已略過或已非因待辦結案時照樣連上，但不改變那張卡的狀態。
- 控制台、Mini App 與 Telegram 按鈕顯示卡片連著的待辦（多筆時列出全部編號）。

## Non-Goals

- 一筆待辦連多張卡。
- 改變「加入待辦」按鈕建立待辦的方式。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`：新增「An Advice can have several todos」。
- `inbox-http-api`：修改「Advice follows its todo」（一對多、全部完成才結案、mytodo_update 可連結）。

## Impact

- Affected specs: inbox-proactive-advice, inbox-http-api
- Affected code: 資料（新關聯表或改用 todos 來源、`todo_ref` 去留，待 dev:dba 審）、database/repository/inbox_advice_todo.go 與所有讀 `todo_ref` 的地方（約 20 檔：清單分類、按鈕、自動代問、結案判斷、heartbeat 來源等）、services/mcp（mytodo_add／mytodo_update）、views（控制台與 Mini App 卡片顯示）
- 測試與文件：contract-tests、scripts/test-views.cjs、scripts/test-mini.cjs、CHANGELOG.md