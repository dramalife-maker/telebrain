## Why

擁有者要把工作和個人的 Claude 帳號分開（2026-12-23 討論定案）：例如工作室用公司帳號、主場用個人帳號。Claude Code 以 `CLAUDE_CONFIG_DIR` 指定設定資料夾，每個資料夾各有自己的登入、設定與對話紀錄。telebrain 已能有多個 claude-code Provider、各自帶環境變數，但畫面上看不出某個 Provider 登入的是哪個帳號，設定也容易填錯。

## What Changes

- claude-code 的 Provider 多一個「帳號資料夾」`config_dir`；啟動時以 `CLAUDE_CONFIG_DIR` 傳給 agent。空白代表這台電腦預設的 Claude 登入，現有設定不用動。
- 設定頁的 Provider 區顯示可複製的登入指令，以及帳號狀態：email 與方案、還沒登入、或用 API key。
- 資料夾還沒登入時，這個 Provider 不能啟動，不會改用預設帳號。
- 改帳號資料夾前先確認；改了之後，用這個 Provider 的主場與話題對話會重新開始，主場先做摘要；工作室 PM 下次從筆記重開。
- Provider 的環境變數不能自己填 `CLAUDE_CONFIG_DIR`。

## Non-Goals

- Codex（`CODEX_HOME`）、Cursor、Antigravity 的多帳號。
- 讀各帳號的額度、額度用完時提醒或自動換帳號。
- 在大腦、排程、工作室的 Provider 下拉選單顯示 email。
- 在畫面上登入：登入由擁有者在終端機執行指令。

## Impact

- Affected specs: settings-sqlite-store, setup-wizard
- Affected code: migration（`providers.config_dir`）、`domain/settings/providers.go`、`database/repository/settings.go`、設定 API、`services/agent`（啟動環境、帳號狀態）、`services/brain` 與 `services/studio`（改資料夾後重開）、`views/js/settings/providers.js`、`scripts/test-views.cjs`、`docs/subsystems/`、`CHANGELOG.md`
