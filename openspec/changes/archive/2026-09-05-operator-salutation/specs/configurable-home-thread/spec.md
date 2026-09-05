## MODIFIED Requirements

### Requirement: Startup hello is delivered to the operator home key

After the brain becomes ready, the system SHALL send the startup hello message to `chat.group_id` using the operator home internal thread id (omitting the API thread field when home is `None`, otherwise targeting that topic). The hello body content rules (current brain agent name, optional model, and optional operator salutation when configured) SHALL remain unchanged by this home-thread capability.

#### Scenario: Hello uses configured home thread

- **WHEN** telebrain finishes brain startup and `home_thread_id` is `42`
- **THEN** the hello message is sent to `group_id` with internal thread `"42"`

#### Scenario: Hello without home_thread_id targets General

- **WHEN** telebrain finishes brain startup and `home_thread_id` is omitted
- **THEN** the hello message is sent to `group_id` with internal thread `None`
