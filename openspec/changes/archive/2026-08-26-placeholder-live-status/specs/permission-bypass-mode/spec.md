## MODIFIED Requirements

### Requirement: Bypass state is visible during and after each run

While the bypass flag is enabled, every CHAT-triggered run's repeatedly-edited status message SHALL be prefixed with a bypass indicator. This includes coarse-grained live-status placeholder edits defined by `placeholder-live-status` (thinking, tooling, still-working, and maybe-stuck labels). In a run's final report, any permission decision that was `Decision.ALLOW` only because the bypass flag overrode what would have been `Decision.ASK` SHALL be recorded distinctly from a decision that was `Decision.ALLOW` for another reason (writable project, read action) or from a decision the user answered directly through the chat prompt.

#### Scenario: Run status message shows bypass indicator

- **WHEN** bypass is enabled and a CHAT-triggered run is in progress
- **THEN** the run's status message text starts with a visible bypass marker

#### Scenario: Live-status placeholder shows bypass indicator

- **WHEN** bypass is enabled and a chat-triggered turn edits the placeholder to a coarse live-status label
- **THEN** that edited placeholder text starts with the same visible bypass marker used for other in-progress status messages

#### Scenario: Final report distinguishes bypass-allowed actions

- **WHEN** a run's final report lists actions from its audit trail
- **THEN** an action that was auto-allowed because bypass overrode an `ASK` is labeled differently from an action the user explicitly allowed, denied, or that was auto-allowed for a non-bypass reason
