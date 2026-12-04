## MODIFIED Requirements

### Requirement: Advice sessions start without home context

A new advice session SHALL NOT receive the briefing, the memories, the summary or the recorded system prompt of the home conversation; its working directory SHALL be the home of its agent, as for every conversation session in `agent-session-home`, and it SHALL receive the accessible project list and memory file prompt defined there. Every turn SHALL carry the advice note of that advice.

#### Scenario: New session gets no memories

- **GIVEN** the home conversation has memories and a summary
- **WHEN** the first turn of `#12` opens its session
- **THEN** the session receives no briefing, memory or summary prompt

#### Scenario: Advice session works in the agent home

- **GIVEN** the brain agent `test` has id `7` and no custom home
- **WHEN** the first turn of `#12` opens its session
- **THEN** its working directory is the default home of agent `7`
