## ADDED Requirements

### Requirement: Schedule summaries include the prompt content

Any text returned by `schedule_add`, `schedule_edit`, or `schedule_list` that summarizes a schedule SHALL include that schedule's `prompt` content. The summary for a single schedule (as returned by `schedule_add` or `schedule_edit`) SHALL include the `prompt` in full, without truncation. The summary for each schedule within a `schedule_list` listing SHALL include the `prompt` truncated to at most 60 characters, with an ellipsis appended when the `prompt` exceeds that length, and shown in full (no ellipsis) when the `prompt` is 60 characters or fewer.

#### Scenario: Creating a schedule echoes the full prompt

- **WHEN** `schedule_add` successfully creates a schedule
- **THEN** the returned confirmation text contains the exact `prompt` that was passed in, in full

#### Scenario: Editing a schedule echoes the full current prompt

- **WHEN** `schedule_edit` successfully updates a schedule (regardless of which fields were changed)
- **THEN** the returned confirmation text contains the schedule's current full `prompt`

#### Scenario: Listing schedules truncates a long prompt

- **WHEN** `schedule_list` is called and a schedule's `prompt` is longer than 60 characters
- **THEN** that schedule's line in the listing shows the first 60 characters of the `prompt` followed by an ellipsis

#### Scenario: Listing schedules shows a short prompt in full

- **WHEN** `schedule_list` is called and a schedule's `prompt` is 60 characters or fewer
- **THEN** that schedule's line in the listing shows the full `prompt` with no ellipsis

##### Example: truncation boundary

| prompt length | Listing shows |
| --- | --- |
| 40 chars | all 40 characters, no ellipsis |
| 60 chars | all 60 characters, no ellipsis |
| 61 chars | first 60 characters, then an ellipsis |
| 200 chars | first 60 characters, then an ellipsis |
