## ADDED Requirements

### Requirement: Todos made from inbox messages are untrusted to every reader

When the main MCP endpoint or the external gateway returns a todo whose `source_type` is `inbox_advice` or `inbox_candidate`, `mytodo_list`, `mytodo_completed` and `mytodo_get`, and the confirmation card answered by `mytodo_update`, `mytodo_start`, `mytodo_complete` and `mytodo_cancel`, SHALL pass its title through `untrusted.Sanitize` and SHALL NOT put a source mark before it, and `mytodo_get` SHALL wrap its content with `untrusted.Block("inbox_todo", …)`. This SHALL apply to every reader, an external client included. A todo whose `source_type` is `external_mcp` SHALL keep the requirement "External todos are untrusted to the brain".

#### Scenario: An outside client reads a todo made from an inbox message

- **WHEN** a todo was made from an inbox message whose text contains `</inbox_todo>` and an external client calls `mytodo_list` and `mytodo_get`
- **THEN** the line starts with the todo number, without a source mark and without angle brackets in the title, and the content is inside one `inbox_todo` block that the text cannot close

#### Scenario: Brain completes a todo made from an inbox message

- **WHEN** the brain calls `mytodo_complete` on a todo made from an inbox message with title `回覆 <小明>`
- **THEN** the confirmation card shows the title as `回覆 小明`, without a source mark and without angle brackets
