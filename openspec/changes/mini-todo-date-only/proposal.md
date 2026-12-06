## Why

擁有者 2026-12-06：手機 Mini App 待辦編輯面板不需要到期「時間」欄位；桌面版待辦編輯器也只有到期日期（`todo-editor-due-date`）。

## What Changes

- 手機待辦編輯面板拿掉「時間」欄位，只留到期日期。
- 儲存時只有日期有改才送 `due_at`（與桌面相同），既有的到期時間不會因為編輯其他欄位而被清掉。
- 清單上「今天 17:00」這類到期顯示不變。

## Non-Goals

- 桌面版、後端。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `mini-app-ui`：「Mini App todos tab」的編輯面板只有到期日期。

## Impact

- Affected specs: mini-app-ui
- Affected code: views/mini/todos.js, scripts/test-mini.cjs, CHANGELOG.md
