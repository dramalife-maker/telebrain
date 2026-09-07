## ADDED Requirements

### Requirement: Operators can trigger inbox digest immediately through MCP

The system SHALL expose an MCP tool named `inbox_digest_run` that starts one inbox digest execution using the same analysis, summary, and confirmation pipeline as the built-in scheduled digest job. The forced run SHALL build a digest window ending at the current time and starting at the last successful digest period end when one exists (otherwise using the same first-run previous-slot rule as the scheduler helpers), and SHALL NOT require the current local clock to equal a configured `digest_times` entry. A successful `Ran` outcome SHALL advance the completed-period marker to that window end. When no valid user-client session is available, the tool SHALL return a clear text result and SHALL NOT write summaries or send a confirmation list. The tool SHALL return a concise text result describing the outcome and period identity when applicable.

#### Scenario: MCP force run executes outside configured clock times

- **WHEN** a valid user-client session exists
- **AND** local time is not equal to any configured digest clock time
- **AND** a caller invokes `inbox_digest_run`
- **THEN** the digest pipeline runs for a window ending at now
- **THEN** a successful run advances the completed-period marker to that window end

#### Scenario: MCP force run with no session is a no-op with clear text

- **WHEN** no valid user-client session exists
- **AND** a caller invokes `inbox_digest_run`
- **THEN** the response clearly indicates the digest was skipped for inactivity or missing session
- **THEN** no confirmation list is sent for that call

#### Scenario: MCP force run shares scheduled pipeline behavior

- **WHEN** `inbox_digest_run` runs successfully with candidates in the forced window
- **THEN** period summaries and bot-home confirmation follow the same rules as a scheduled digest run

##### Example: mid-afternoon force after morning completion

- **GIVEN** last completed period end is `2026-09-07T04:30:00Z` (12:30 Taipei)
- **AND** now is `2026-09-07T06:00:00Z` (14:00 Taipei), which is not a digest_times slot
- **WHEN** `inbox_digest_run` is invoked with a valid session
- **THEN** the run uses a window ending at now and starting at the last completed end
- **THEN** on success `last_digest_end` becomes that now instant
