## Purpose

記錄每一次 AI 回合的種類、模型與耗時，讓擁有者能從日誌估算 telebrain 的 AI 用量。

## ADDED Requirements

### Requirement: Every AI turn writes one usage log line

Every prompt telebrain sends to an agent — isolated one-shot turns, new-session schedule and followup runs, and turns on an existing session — SHALL write exactly one Info log line with message `ai run` when the turn ends, whether it succeeded, failed or timed out. The line SHALL carry `kind` (a fixed code naming the job), `agent`, `model`, `effort`, `duration_ms` and `ok`. When the backend reports token usage the line SHALL also carry the reported token counts; otherwise it SHALL omit them. The line SHALL NOT contain prompt text, answer text, chat ids or message content.

#### Scenario: Background advice analysis is logged

- **WHEN** the inbox advice step runs an analysis turn that succeeds
- **THEN** the daily log gains one line with `msg="ai run"`, `kind=advice_analysis`, the agent and model used, a `duration_ms` and `ok=true`

#### Scenario: Failed turn is logged

- **WHEN** a digest classification turn times out
- **THEN** the daily log gains one line with `kind=digest_classify` and `ok=false`

#### Scenario: Turn on an existing session is logged

- **WHEN** a heartbeat turn is sent to the live main session
- **THEN** the daily log gains one line with `kind=heartbeat`

#### Scenario: No content in the line

- **WHEN** any AI turn is logged
- **THEN** the line contains none of the prompt or answer text