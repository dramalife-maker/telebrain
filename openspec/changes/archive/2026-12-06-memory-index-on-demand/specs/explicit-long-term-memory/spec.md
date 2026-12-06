## MODIFIED Requirements

### Requirement: New main-chat sessions receive the memory list after briefing

When telebrain opens a **new** underlying ACP session for a main-chat key (as defined by the operator home classification: with `home_thread_id` unset, `thread_id` absent / NULL; with `home_thread_id` set, the `(group_id, home)` key only) and at least one memory row that is visible for that key (global entries plus entries scoped to that exact chat/thread) and not expired, the system SHALL send one silent prompt turn containing a **title index** of those memories after the main-chat briefing (and after project/thread system prompts when those apply). The index SHALL group memories by `tag` (tagged groups in lexical order, untagged last, ids ascending within a group); a memory with a `title` SHALL appear as one line with its id and title (plus its expiry date when set); a memory without a `title` SHALL appear with its full content; global memories SHALL keep the global marker. The turn SHALL tell the brain to read details with `memory_get` and search with `memory_search`. Expired memories SHALL NOT appear. When no visible unexpired memory exists for that key, the system SHALL NOT send that extra turn. Non-main-chat keys (including task topics and, when home is set, `(group_id, None)`) SHALL NOT receive this memory injection. Successful resume (`is_new` false) SHALL NOT reinject the memory list solely because visible memories exist.

#### Scenario: New main-chat session is injected with global and own-scope memories

- **GIVEN** a global memory and a memory scoped to chat `C` thread `T`
- **WHEN** a new underlying ACP session is opened for main-chat key `(C, T)`
- **THEN** after system prompts and briefing, telebrain prompts the new session with an index listing both memories
- **AND** that injection turn is not relayed to the user as a chat message

#### Scenario: Titled memories are injected as titles only

- **GIVEN** a visible memory with title `ProjectX v2.3 部署時間`, tag `ProjectX`, expiry `2026-12-12`, and long content
- **WHEN** a new main-chat session is opened
- **THEN** the index contains a `[ProjectX]` group with a line holding the id, the title and `2026-12-12`
- **AND** the content of that memory is not in the injection turn

#### Scenario: Untitled memories are injected in full

- **GIVEN** a visible memory with no title and content `稱呼我老闆，回覆用繁體中文並保持簡短`
- **WHEN** a new main-chat session is opened
- **THEN** the injection turn contains that full content under the untagged group

#### Scenario: Expired memories are not injected

- **GIVEN** the only visible memory has `expires_at` before today in Taiwan time
- **WHEN** a new main-chat session is opened
- **THEN** telebrain does not send a memory injection turn

#### Scenario: New main-chat session does not receive another thread's memory

- **GIVEN** a memory scoped to chat `C` thread `T1` and no memory scoped to `(C, T2)` or global
- **WHEN** a new underlying ACP session is opened for main-chat key `(C, T2)`
- **THEN** telebrain does not send a memory-list injection turn for that session

#### Scenario: Task topics skip memory injection

- **WHEN** a new underlying ACP session is opened for a non-main-chat key
- **THEN** telebrain does not send a memory-list injection turn for that session

#### Scenario: Configured home receives injection; General on group_id does not

- **GIVEN** `group_id = G`, `home_thread_id = 42`, and at least one memory row visible for `(G, "42")`
- **WHEN** a new session opens for `(G, "42")`
- **THEN** that session receives the memory-list injection
- **WHEN** a new session opens for `(G, None)`
- **THEN** that session does not receive the memory-list injection unless a global memory row exists

### Requirement: Brain can manage memories via MCP tools

The telebrain MCP server SHALL expose `memory_add`, `memory_list`, `memory_update`, `memory_remove`, `memory_get`, and `memory_search` tools with the same durable store as `/remember`. Those tool names SHALL be included in the brain tool allowlist and permission-title generation used for the resident brain. The main-chat briefing SHALL tell the brain to use these tools for durable preferences and constraints, and SHALL distinguish them from short-lived session context.

`memory_add` SHALL always write a thread-scoped entry bound to the calling session's `chat_id` and `message_thread_id`; it SHALL NOT accept a parameter to write a global entry; it SHALL accept optional `title`, `tag`, and `expires_at`. `memory_list` SHALL return only unexpired global entries plus unexpired entries scoped to the calling session's exact `chat_id`/`message_thread_id`, one line per entry with id, tag, and display title. `memory_update` SHALL only change an entry whose `chat_id`/`message_thread_id` exactly match the calling session's; it SHALL accept optional `content`, `title`, `tag`, and `expires_at`, require at least one of them, treat an empty `title`/`tag`/`expires_at` as clearing that field, apply the same trimmed-empty and maximum-character checks as add to `content` when given, and SHALL NOT change scope columns; it SHALL NOT update a global entry or an entry scoped to a different chat/thread. `memory_remove` SHALL only delete an entry whose `chat_id`/`message_thread_id` exactly match the calling session's; it SHALL NOT delete a global entry or an entry scoped to a different chat/thread.

#### Scenario: memory_add persists a thread-scoped row

- **WHEN** the brain calls `memory_add` with non-empty content, title `部署時間`, tag `ProjectX` from a session bound to chat `C` thread `T`
- **THEN** a `memories` row is inserted with that content, title and tag, `chat_id = C`, `message_thread_id = T`
- **AND** the tool result identifies the new id

#### Scenario: memory_list returns global and own-scope entries

- **WHEN** the brain calls `memory_list` from a session bound to chat `C` thread `T`
- **THEN** the tool result includes each unexpired global entry and each unexpired entry scoped to `(C, T)`, with id, tag, display title, and whether it is global
- **AND** the tool result does not include entries scoped to a different chat or thread

#### Scenario: memory_update replaces own-scope content

- **WHEN** the brain calls `memory_update` with an id whose `chat_id`/`message_thread_id` match the calling session's and non-empty content within the max length
- **THEN** that row's content is replaced
- **AND** its scope columns are unchanged

#### Scenario: memory_update changes title, tag and expiry only

- **WHEN** the brain calls `memory_update` on its own entry with only `expires_at = 2026-12-20` and `tag = ""`
- **THEN** that row's expiry becomes `2026-12-20` and its tag is cleared
- **AND** its content and title are unchanged

#### Scenario: memory_update cannot update a global entry

- **WHEN** the brain calls `memory_update` with the id of a global entry
- **THEN** the tool result is the same "not found" error as an unknown id
- **AND** no row content is changed

#### Scenario: memory_update cannot update another thread's entry

- **WHEN** the brain calls `memory_update` with the id of an entry scoped to a different chat or thread than the calling session's
- **THEN** the tool result is the same "not found" error as an unknown id
- **AND** no row content is changed

#### Scenario: memory_remove deletes only the caller's own-scope entry

- **WHEN** the brain calls `memory_remove` with an id whose `chat_id`/`message_thread_id` match the calling session's
- **THEN** that row is deleted

#### Scenario: memory_remove cannot delete a global entry

- **WHEN** the brain calls `memory_remove` with the id of a global entry
- **THEN** the tool result is the same "not found" error as an unknown id
- **AND** no row is deleted

#### Scenario: memory_remove cannot delete another thread's entry

- **WHEN** the brain calls `memory_remove` with the id of an entry scoped to a different chat or thread than the calling session's
- **THEN** the tool result is the same "not found" error as an unknown id
- **AND** no row is deleted

#### Scenario: Allowlisted permission titles include memory tools

- **WHEN** the brain permission gate evaluates an allowlisted title for `memory_add`, `memory_get` or `memory_search`
- **THEN** the gate allows that ask

## ADDED Requirements

### Requirement: Memories carry title, tag, expiry and source

Each memory SHALL have optional `title` (trimmed, at most 60 characters), `tag` (trimmed, at most 30 characters), `expires_at` (a `YYYY-MM-DD` date in Taiwan time, valid through that day), and `source_advice_id` (the inbox advice it came from). An empty `title` or `tag` SHALL be stored as absent. Writes with a longer `title` or `tag`, or a malformed `expires_at`, SHALL be rejected without changing any row. The display title of a memory SHALL be its `title` when present, otherwise the first 30 characters of its content followed by `…` when truncated. Existing memories SHALL keep these fields absent after the migration.

#### Scenario: Display title falls back to content

- **GIVEN** a memory without title whose content is 50 characters long
- **WHEN** its display title is computed
- **THEN** it is the first 30 characters of the content followed by `…`

#### Scenario: Expiry is inclusive of its day

- **GIVEN** a memory with `expires_at = 2026-12-12`
- **WHEN** it is checked on 2026-12-12 in Taiwan time
- **THEN** it is not expired
- **WHEN** it is checked on 2026-12-13 in Taiwan time
- **THEN** it is expired

#### Scenario: Malformed expiry is rejected

- **WHEN** a memory is added with `expires_at = 2026/12/12`
- **THEN** the write is rejected with an expiry format error
- **AND** no row is inserted

### Requirement: Brain can read and search memories on demand

`memory_get` SHALL accept up to 10 ids and return, for each memory visible to the calling session (global or its exact scope), the id, display title, tag, expiry, whether it is expired, and full content, followed by up to 3 related unexpired visible memories (id and display title) chosen by the similarity rule. An id that does not exist or is not visible SHALL produce the same "not found" text as other memory tools. `memory_search` SHALL accept a non-empty `keyword` and optional `tag`, and return up to 20 unexpired visible memories whose title or content contains the keyword (case-insensitive substring) and, when given, whose tag equals `tag`, one line each with id, tag, and display title; when none match it SHALL say so. Both tools SHALL be read-only.

#### Scenario: memory_get returns full content with related titles

- **GIVEN** visible memories #231 (tag `ProjectX`, title `ProjectX v2.3 部署時間`) and #198 (tag `ProjectX`, title `ProjectX 測試環境網址`)
- **WHEN** the brain calls `memory_get` with ids `[231]`
- **THEN** the result contains the full content of #231
- **AND** a related line names #198 and its title

#### Scenario: memory_get hides another thread's memory

- **WHEN** the brain calls `memory_get` with the id of a memory scoped to a different chat or thread
- **THEN** the result is the "not found" text for that id

#### Scenario: memory_search matches content and filters by tag

- **GIVEN** visible unexpired memories #231 (tag `ProjectX`, content mentions `18:00`) and #40 (tag `部門`, content mentions `18:00`)
- **WHEN** the brain calls `memory_search` with keyword `18:00` and tag `ProjectX`
- **THEN** the result lists #231
- **AND** the result does not list #40

### Requirement: Memory add reports similar memories

After a successful `memory_add`, the tool result SHALL list up to 3 other visible memories (expired ones included and marked) that are similar to the new one, and SHALL tell the brain to update the old entry and remove duplicates when they describe the same thing. Similarity SHALL score +2 when both memories have the same non-empty tag and +1 per distinct character bigram shared by their display titles (ignoring whitespace and punctuation); memories scoring at least 2 SHALL be listed by score descending, then id descending. The add itself SHALL NOT be blocked by similarity.

#### Scenario: Similar expired memory is reported on add

- **GIVEN** a visible expired memory #17 with tag `ProjectX` and title `ProjectX v2.2 部署時間`
- **WHEN** the brain adds a memory with tag `ProjectX` and title `ProjectX v2.3 部署時間`
- **THEN** the result reports the new id
- **AND** it lists #17 as similar and marks it expired

#### Scenario: Unrelated memories are not reported

- **GIVEN** the only other visible memory has no tag and a title sharing no bigram with the new title
- **WHEN** the brain adds a memory
- **THEN** the result lists no similar memory

### Requirement: Expired memories are hidden from the brain

Expired memories SHALL NOT be deleted automatically and SHALL still count toward the per-scope maximum. They SHALL NOT appear in the session injection, `memory_list`, `memory_search`, or the related list of `memory_get`; `memory_get` by id SHALL still return them marked as expired.

#### Scenario: Expired memory is readable by id only

- **GIVEN** a visible memory #17 that is expired
- **WHEN** the brain calls `memory_list` and `memory_search` with a keyword in its title
- **THEN** neither result lists #17
- **WHEN** the brain calls `memory_get` with `[17]`
- **THEN** the result contains #17 marked as expired

### Requirement: Console memory section groups by tag and edits all fields

`GET /api/memories` SHALL include `title`, `display_title`, `tag`, `expires_at`, `expired`, and `source_advice_id` for each memory; `POST` and `PUT /api/memories` SHALL accept `title`, `tag`, and `expires_at` with the same validation, where on `PUT` an omitted field is unchanged and an empty string clears it. `GET /api/memories/tags` SHALL return the distinct non-empty tags in lexical order. The console memory section SHALL group memories by tag (untagged last), show each memory's id, display title, scope, expiry (`永久` or the date), and a link to its source advice when that advice still exists, allow in-place editing of title, tag (with suggestions from used tags), content and expiry (with +1 week, +1 month and permanent shortcuts), filter rows with a search box using the same substring rule as `memory_search`, and place expired memories in a collapsed section at the bottom.

#### Scenario: Memory list groups by tag with expired collapsed

- **GIVEN** memories tagged `ProjectX`, untagged memories, and one expired memory
- **WHEN** the owner opens the console memory section
- **THEN** the `ProjectX` group appears before the untagged group
- **AND** the expired memory is inside a collapsed `已過期` section

#### Scenario: Owner extends an expiry in place

- **WHEN** the owner edits a memory, presses `+1 週`, and saves
- **THEN** `PUT /api/memories/{id}` is sent with the new `expires_at`
- **AND** the row shows the new date

#### Scenario: Clearing a tag through the API

- **WHEN** `PUT /api/memories/{id}` is sent with `{"tag": ""}`
- **THEN** that memory's tag is cleared
- **AND** its content, title and expiry are unchanged
