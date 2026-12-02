## ADDED Requirements

### Requirement: AI suggestion samples read-only option sources

After the agent's suggestion is parsed, for each suggested parameter with an `options_source`, the system SHALL call that tool once on the server with the suggestion's arguments when the tool is read-only, and SHALL NOT call it otherwise. A tool is read-only when its MCP annotations set `readOnlyHint` true, or when they do not set `destructiveHint` true and its name starts with `list`, `get`, `search`, `find`, `query` or `fetch` (ignoring case). From the result the system SHALL build a shape description holding only the paths, JSON types and key names of the structured content or of the text parsed as JSON, at most 3 levels deep and at most 50 keys per level, and SHALL NOT include any value. It SHALL ask the agent, with that shape, to choose `list_path`, `value_path` and `label_path`, SHALL parse the result with the chosen paths by the rules of the options cache, and SHALL use the chosen paths and return the parsed `options` with the suggested parameter only when that parse succeeds. When the tool is not called, the call fails, the agent fails or the parse fails, the suggestion SHALL keep the first proposed paths and SHALL return `options_note` for that parameter saying why (`工具未標示唯讀，未試抓`, the fetch error, or the parse error), with the token masked. The suggestion SHALL still succeed in every one of these cases. The whole suggestion, including these calls, SHALL stay within the existing suggestion timeout.

#### Scenario: Paths come from the real result

- **GIVEN** a fake server whose read-only `list_projects` returns `{"result":{"items":[{"key":"MIR","title":"MIR 專案"}]}}` and an agent that first guesses `list_path` `projects`
- **WHEN** the suggestion is made and the agent, given the shape, picks `result.items`, `key` and `title`
- **THEN** the suggested `project` parameter has `list_path` `result.items` and returns one option `MIR` labelled `MIR 專案`

#### Scenario: Shape carries no values

- **WHEN** the system asks the agent to choose the paths for that result
- **THEN** the prompt contains `result.items`, `key` and `title` and does not contain `MIR 專案`

#### Scenario: Tool that may write is not called

- **GIVEN** a suggested options source `sync_projects` without annotations
- **WHEN** the suggestion is made
- **THEN** `sync_projects` is not called and the parameter's `options_note` is `工具未標示唯讀，未試抓`

### Requirement: Options fetch errors show where lists are

When a fetch of options finds no list at `list_path`, the error SHALL list up to 5 paths, at most 3 levels deep, where the result holds a list, as `選項來源的回傳在 <list_path> 找不到清單；回傳裡的清單在：<path>、<path>`, or `回傳裡沒有清單` when there is none, and SHALL NOT include any value of the result. When the structured content has no list at `list_path`, the fetch SHALL read the text content parsed as JSON before failing. The connector dialog SHALL show each listed path as a control that sets the parameter's `list_path` to it. Every failed fetch of options SHALL be logged at WARN with the connector id, parameter name, tool name and error, without the token or the result.

#### Scenario: Error names the real list

- **GIVEN** an options source with `list_path` `projects` whose tool returns `{"data":{"items":[{"id":"1"}]}}`
- **WHEN** the options are fetched
- **THEN** the error is `選項來源的回傳在 projects 找不到清單；回傳裡的清單在：data.items`

#### Scenario: Text JSON is read when structured content lacks the list

- **GIVEN** a tool result whose structured content is `{"ok":true}` and whose text is `{"projects":[{"id":"1","name":"A"}]}`
- **WHEN** the options are fetched with `list_path` `projects`
- **THEN** one option `1` labelled `A` is returned
