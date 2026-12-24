## ADDED Requirements

### Requirement: Owner adds and removes Claude Providers

The AI Provider tab of `claude-code` SHALL have an icon button `新增 Provider` that adds a provider of kind `claude-code` to the form with a name the owner types (1 to 40 characters after trimming, unique among providers, compared without regard to case), an empty command, default args, no environment variables and an empty `帳號資料夾`, given the next unused positive id; it SHALL be stored by the existing save and apply flow. Each `claude-code` provider other than the default one of the kind (the smallest id) SHALL have an icon button `刪除 Provider`; deleting SHALL ask first, and SHALL be refused, also by the save, with a message naming what uses the provider while any agent or studio references it. The default provider SHALL NOT be deletable.

#### Scenario: Owner adds a work provider

- **WHEN** the owner presses `新增 Provider` on the claude-code tab, names it `Claude（工作）` and saves and applies
- **THEN** a second claude-code provider `Claude（工作）` is stored with an empty account folder and shows its own account folder field and login line

#### Scenario: Provider in use is not deleted

- **GIVEN** agent `工作助理` uses provider `Claude（工作）` and studio `W-2` also uses it
- **WHEN** the owner presses `刪除 Provider` on it
- **THEN** the deletion is refused naming `工作助理` and `W-2` and the provider stays

#### Scenario: Default provider cannot be deleted

- **THEN** the default `Claude Code` provider has no `刪除 Provider` button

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

## MODIFIED Requirements

### Requirement: AI Provider tab edits launch settings

Each AI Provider tab SHALL let the operator edit the provider's command, args and environment variables, showing that empty command and args mean the defaults and listing environment variables by name with masked values. Saving SHALL go through the existing save and apply flow. The Agent editor's AI Provider field SHALL choose one provider by display name. The setup wizard SHALL save the brain agent referencing the default provider of the chosen kind.

#### Scenario: Add an environment variable

- **WHEN** the operator adds `HTTPS_PROXY=http://127.0.0.1:8080` on the Claude Code tab and saves and applies
- **THEN** the provider stores the variable and the tab shows it by name with a masked value

#### Scenario: Agent picks a provider

- **GIVEN** providers `Claude Code` and `Claude Code (2)`
- **WHEN** the operator edits an agent
- **THEN** the AI Provider field lists both by name and saving stores the chosen provider id

