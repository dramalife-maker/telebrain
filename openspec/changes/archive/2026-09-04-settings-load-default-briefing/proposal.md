## Why

Settings 的 briefing 欄位在 NULL 時顯示空白，使用者看不到內建預設（含 tool／FYR／richMessage 說明），容易在不知情下整份覆寫。需要一鍵載入預設到編輯器，方便檢視與修改。

## What Changes

- 大腦分類的 briefing 編輯區旁新增「載入預設」按鈕。
- 按下後以程式內建預設模板填入 textarea（含 `{{agents}}`）；不自動存檔。
- 前端取得的預設文案必須與 `default_brain_briefing_template` 同源，不得在 HTML／JS 另維一份。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `settings-web-ui`: Brain 分類可一鍵載入內建 briefing 預設到編輯器。
- `brain-briefing-settings`: 內建預設模板可被 Settings UI 讀取（唯讀、非持久化）。

## Impact

- Affected specs: `settings-web-ui`, `brain-briefing-settings`
- Affected code:
  - Modified: `src/brain.rs`, `src/settings/handlers.rs`, `src/settings/page.html`, `src/settings/tests.rs`
