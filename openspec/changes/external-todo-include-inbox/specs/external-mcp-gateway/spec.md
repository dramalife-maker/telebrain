## REMOVED Requirements

### Requirement: Inbox-derived todos are hidden from external clients

**Reason**: The owner decided on 2026-12-13 that todos are the owner's own and outside AI clients shall see all of them, including those created from the inbox and their full content; only the inbox itself stays unavailable.
**Migration**: External `mytodo_list`, `mytodo_completed` and `mytodo_get` return every todo the main endpoint returns, unfiltered; no data change.

## MODIFIED Requirements

### Requirement: Each client sees only its whitelisted tools

The system SHALL define `ExternalTools()` as `memory_list`, `memory_get`, `memory_search`, `mytodo_list`, `mytodo_get`, `mytodo_completed`, `mytodo_add` and `datetime_now`. The tools offered to a client SHALL be the intersection of its stored tool names and `ExternalTools()`; a client with no stored tools SHALL be offered none. The memory tools SHALL return every unexpired global memory whatever its tag, never a habit memory and never a chat-scoped memory. Calling a tool the client is not offered SHALL be recorded with outcome `denied`.

#### Scenario: Stored names outside the cap are not offered

- **WHEN** a client's stored tools are `memory_list` and `send_message` and it calls `tools/list`
- **THEN** the list contains `memory_list` only

#### Scenario: Memory scope of a client

- **WHEN** a client offered the memory tools lists, searches and gets memories
- **THEN** global unexpired memories of every tag appear, and a chat-scoped memory and a habit memory do not

### Requirement: Clients are managed from the console

The settings page SHALL offer an "外部 AI 連線" page under the AI group, worded for non-engineers, backed by same-origin console APIs under `/settings/api/mcp-clients` to list, create, edit (enabled, tools), rotate the token of, and delete clients, working whether or not the bot is running. Creating a client or rotating its token SHALL return the full token in that response only and store only its SHA-256 and a 6-character hint; listing SHALL never return a token or a hash. Rotating SHALL make the previous token fail on the next request. A tool name outside `ExternalTools()`, a blank or duplicate name, or a name over 40 characters SHALL be refused with 400 naming the problem, writing nothing. Deleting SHALL remove the client's idempotency and call records and the client in one transaction, after a confirmation in the page. Connecting an AI SHALL be a three-step dialog: choose the AI (Claude, Muse or another name), choose what it can see (memories, the todo list, adding todos; `datetime_now` always), then show the connection URL and the key, each with a copy button, with steps worded for the chosen AI. When `mcp_gateway.allowed_hosts` is empty the page SHALL show a three-step setup checklist whose last step takes the URL the owner pastes, saves its host to `mcp_gateway.allowed_hosts` and turns `mcp_gateway.enabled` on.

#### Scenario: Token is shown once

- **WHEN** the owner creates client `claude` on the settings page and then reloads the list
- **THEN** the create response showed a token starting with `telebrain-ext-`, and the list shows the hint but no token

#### Scenario: Unknown tool is refused

- **WHEN** a create request has tools `memory_list` and `send_message`
- **THEN** the response is 400 naming `send_message` and no client is created

#### Scenario: Rotating revokes the old token

- **WHEN** the owner rotates the token of `claude`
- **THEN** a request with the old token gets 401 and one with the new token is served

#### Scenario: Choices map to tools

- **WHEN** the owner connects Muse choosing memories and the todo list but not adding todos
- **THEN** the created client has tools `memory_list`, `memory_get`, `memory_search`, `mytodo_list`, `mytodo_get`, `mytodo_completed` and `datetime_now`

#### Scenario: Setup checklist saves the host

- **WHEN** `allowed_hosts` is empty and the owner pastes `https://box.tail1.ts.net/` in the last setup step
- **THEN** `mcp_gateway.allowed_hosts` becomes `["box.tail1.ts.net"]` and `mcp_gateway.enabled` becomes true

#### Scenario: Remove clears the client's records

- **WHEN** a client with call and idempotency records is deleted
- **THEN** the client, its tools, call records and idempotency records are gone and other clients' records remain
