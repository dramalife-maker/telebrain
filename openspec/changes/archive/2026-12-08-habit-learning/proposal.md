## Why

擁有者 2026-12-08 想讓 telebrain 像會學習的 AI 同事（參考 Grok Bot）：從擁有者對主動建議的決定中學到習慣，讓建議越來越準。擁有者決定（grill-me）：AI 每天整理、擁有者逐條確認才生效；實驗性功能、預設關閉；原型 `dist/proto/habits.html`（已確認）。

## What Changes

- 新增實驗功能 `features.habit_learning`（預設關）。
- 記錄擁有者對建議的決定（決定紀錄）：略過、還原、改分類、轉待辦、記下來、手動送出回覆（含當時的草稿）、回答待釐清問題。
- 每天 21:00（台灣）若當天有決定紀錄，開一個隔離分析 turn，依當天紀錄、已採用的習慣、30 天內被拒絕的提議，提出最多 5 條習慣（可限定某個來源聊天；與既有習慣重複或矛盾時改提「修改第 N 條」）。
- 提議送到主場話題，每條各有「採用 N／不要 N」按鈕（只有擁有者按得動）；按下後同一則訊息改寫結果。隔天整理時，前一天沒按的提議作廢、不再提。
- 採用的習慣存成標籤 `習慣` 的記憶（可帶來源聊天範圍），修改提議會更新原記憶；被拒絕的 30 天內不再提。
- 初次分析、重新評估、自動代問的 prompt 帶入適用的習慣（全域的，加上符合來源聊天的）。

## Non-Goals

- 同事群組 Bot（之後另開規格；習慣不給同事群組讀）。
- 自動生效、不經確認的學習。
- 回覆提議訊息來討論字句（原型提到，這版不做；擁有者可到記憶頁編輯）。

## Capabilities

### New Capabilities

- `habit-learning`：決定紀錄、每日整理、提議確認、習慣套用。

### Modified Capabilities

(none)

## Impact

- Affected specs: habit-learning（新）
- Affected code:
  - 設定：domain/settings/registry.go（`features.habit_learning`、`state.habit_last_run_date`）、設定頁實驗功能區
  - 資料：新 migration（決定紀錄表、提議表、`memories.habit_chat_id`）、database/repository
  - 決定紀錄寫入點：database/repository/inbox_advice.go（Dismiss、Restore、SetKind）、inbox_advice_todo.go、inbox_advice_memo.go、outbound 手動送出、回答問題（application/inbox/command/advice_thread.go）
  - 每日整理：services/inbox（掛進 Step，比照 AutoAsker.digest 的整點判斷）、services/inbox/advice_agent.go（隔離 turn）
  - 按鈕：services/inbox/telegram.go 分派、新 habit 按鈕處理
  - 套用：domain/inbox/advice_analysis.go、advice_reeval.go、advice_group.go、advice_autoask_prompt.go 與其呼叫端
  - 記憶頁：顯示習慣的適用聊天
- 測試與文件：contract-tests、scripts/test-views.cjs、AGENTS.md、CHANGELOG.md