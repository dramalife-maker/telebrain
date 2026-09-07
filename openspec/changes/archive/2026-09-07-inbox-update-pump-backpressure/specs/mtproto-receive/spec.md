## ADDED Requirements

### Requirement: Update pump must not block on inbox persistence

The long-lived receive path SHALL separate MTProto update pumping from inbox persistence. The pump SHALL advance the grammers update stream (or test double) by mapping eligible new messages into an application queue without waiting for JSONL append or other inbox disk writes to finish. A consumer SHALL read from that queue and invoke the existing capture append path. Slow or deferred dialog listing MUST NOT prevent the pump from starting to dequeue updates after the update stream is live.

#### Scenario: Slow append does not stall the update pump

- **WHEN** the consumer is delayed while persisting an observed message
- **AND** further new messages arrive on the update stream
- **THEN** the pump continues to dequeue updates into the application queue without awaiting those appends

#### Scenario: Dialog listing does not gate the first pumped messages

- **WHEN** the receive loop starts with a live update stream
- **AND** recent-dialog listing is slow or deferred
- **THEN** observed messages are still pumped toward capture without waiting for dialog listing to finish

---

### Requirement: Catch-up must not silently drop updates in the grammers queue

When catch-up is enabled, the system SHALL NOT rely on raising `update_queue_limit` from 100 to another ad-hoc finite number as the sole mitigation for overflows. The system SHALL configure grammers update streaming so that updates are not silently discarded by the library queue-limit path under catch-up (for this change: `update_queue_limit` disabled / `None`), and SHALL apply backpressure in the application queue instead. If the application queue cannot accept messages, the system SHALL surface a warning rather than depending on grammers` silent drop log as the primary control.

#### Scenario: Configuration disables silent library queue drops under catch-up

- **WHEN** the user-client update stream is started with catch-up enabled
- **THEN** the stream configuration does not use the default finite `update_queue_limit` of 100 as the drop mechanism
- **THEN** `update_queue_limit` is `None` (disabled) unless a later change documents a batch-size-based finite limit with explicit rationale

#### Scenario: Application queue pressure is observable

- **WHEN** the application observed-message queue remains full long enough to block the pump
- **THEN** the system emits a warning that indicates queue pressure or blocked send
