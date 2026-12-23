## ADDED Requirements

### Requirement: Claude Provider shows its account

The AI Provider tab of `claude-code` SHALL show, for each provider, an `帳號資料夾` field (empty means `這台電腦預設的 Claude 登入`), a copyable PowerShell line that logs in with that folder (`$env:CLAUDE_CONFIG_DIR="<folder>"; claude` followed by the hint to enter `/login`; for an empty field, `claude` alone), and the account state read from the folder: `已登入 <email>（<plan>）`, `已登入（看不到 email）`, `還沒登入`, or `使用 API key` when the provider's environment variables hold `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN`. The email SHALL come from `oauthAccount.emailAddress` of `.claude.json` in the folder (for an empty field, the home folder's `.claude.json`), the plan from `claudeAiOauth.subscriptionType` of `.credentials.json` in the folder (for an empty field, `~/.claude/.credentials.json`); no token, secret or other content of those files SHALL be sent to the page or written to logs. The state SHALL be read when the tab opens and after a save, and a `重新檢查` icon button SHALL read it again. Saving a changed `帳號資料夾` of a provider SHALL first ask `改了帳號資料夾，用這個 Provider 的對話都會重新開始。要繼續嗎？`; cancelling SHALL keep the form unsaved. The email SHALL NOT be shown in the provider pickers of the brain, schedules or studios.

#### Scenario: Work account shows its email

- **GIVEN** provider `Claude（工作）` with `帳號資料夾` `C:\Users\me\.claude-work`, logged in as `work@company.com` on plan `max`
- **WHEN** the owner opens the claude-code tab
- **THEN** the provider shows `已登入 work@company.com（max）` and the line `$env:CLAUDE_CONFIG_DIR="C:\Users\me\.claude-work"; claude`

#### Scenario: Folder not logged in yet

- **GIVEN** a provider whose folder has no `.credentials.json`
- **THEN** the provider shows `還沒登入` and the login line

#### Scenario: Changing the folder asks first

- **WHEN** the owner changes the `帳號資料夾` of a provider and saves, then cancels the question
- **THEN** nothing is saved
