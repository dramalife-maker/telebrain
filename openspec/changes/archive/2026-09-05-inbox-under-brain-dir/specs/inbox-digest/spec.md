## MODIFIED Requirements

### Requirement: Digest writes per-thread period summaries for later retrieval

Each successful digest SHALL write one UTF-8 Markdown summary file per `(chat_id, thread_id)` pair that had relevant activity in the window. The path SHALL be under the inbox root at `<data_dir>/.brain/inbox`, specifically `summaries/<chat_id>/<thread_key>/<period_id>.md` relative to that root (equivalently documented as `inbox/summaries/...` meaning relative to the inbox root), where `thread_key` is the `thread_id` string, or `_` when `thread_id` is null, and `period_id` is `{YYYYMMDD}-{HHmm}-{HHmm}` for the digest window in `scheduler_timezone`. Distinct topics in the same group SHALL produce distinct files under different `thread_key` directories and SHALL NOT overwrite each other. The file body SHALL contain, in order: a top heading `# Inbox summary`; metadata bullets `chat_id`, `chat_title`, `thread_id`, `thread_title`, `period_start`, `period_end`, `timezone`, `generated_at`; then `## 時段摘要`, `## 待確認請求`, and `## 其他動態`. Empty candidate or other-activity sections SHALL contain the line `（無）`. The brain SHALL retrieve a summary through an MCP tool (for example `inbox_summary_get`) that accepts chat id, thread identity, and period key, without injecting the full summary into the live brain session transcript automatically.

#### Scenario: Summary file created for a DM or General thread

- **WHEN** digest runs for chat `111` with `thread_id` null and activity in the window ending at local `20:00` after a `12:30` start on `2026-09-05` in `Asia/Taipei`
- **THEN** a file exists at `<data_dir>/.brain/inbox/summaries/111/_/20260905-1230-2000.md`

#### Scenario: Two forum topics get separate summary files

- **WHEN** digest runs for group `-100123` with activity in topics `"42"` and `"99"` in the same period `20260905-1230-2000`
- **THEN** files exist at `<data_dir>/.brain/inbox/summaries/-100123/42/20260905-1230-2000.md` and `<data_dir>/.brain/inbox/summaries/-100123/99/20260905-1230-2000.md`
- **THEN** writing the second file does not remove or replace the first file's content

#### Scenario: Summary body has required sections

- **WHEN** a summary file is written
- **THEN** it contains `# Inbox summary`, metadata including `thread_id` and `thread_title`, then `## 時段摘要`, `## 待確認請求`, and `## 其他動態` in that order

#### Scenario: MCP can read a summary

- **WHEN** a caller invokes the inbox summary MCP tool with a chat id, thread identity (`42` or null/`_`), and period key the system understands
- **THEN** the tool returns the stored summary text for that thread or a clear not-found error
- **THEN** the live brain session is not automatically appended with that summary

##### Example: minimal summary with one candidate

- **GIVEN** chat title `客戶群`, thread title `權限`, one unreplied candidate from `小美`, excerpt `請改權限`
- **THEN** the summary metadata includes `thread_title: 權限`
- **THEN** `## 待確認請求` includes a line containing `[客戶群] 小美: 請改權限` and `msg` with the message id
