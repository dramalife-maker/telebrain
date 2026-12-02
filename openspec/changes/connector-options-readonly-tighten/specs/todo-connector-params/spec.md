## ADDED Requirements

### Requirement: Read-only option source names are matched by whole words

For sampling option sources during an AI suggestion, a tool whose MCP annotations do not set `readOnlyHint` true SHALL count as read-only only when all of these hold: its annotations do not set `destructiveHint` true; its name is one of `list`, `get`, `search`, `find`, `query` or `fetch` (ignoring case) or starts with one of them followed by `_`, `-`, `.` or an uppercase letter; and none of the words of its name, split at `_`, `-`, `.` and lowercase-to-uppercase boundaries and compared ignoring case, is `delete`, `remove`, `archive`, `update`, `create`, `set`, `write`, `send`, `move`, `sync`, `add`, `edit`, `put`, `post`, `patch`, `clear`, `reset`, `purge` or `drop`. A tool whose annotations set `readOnlyHint` true SHALL count as read-only. Any other tool SHALL NOT be called during the suggestion.

#### Scenario: Names judged for sampling

- **WHEN** the suggestion samples option sources whose tools have no annotations
- **THEN** each tool is called or not as listed

##### Example: tool names

| Tool | Called |
| ---- | ------ |
| `list_projects` | yes |
| `listProjects` | yes |
| `get-teams` | yes |
| `listings` | no |
| `getAndDelete` | no |
| `fetch_and_archive` | no |
| `list_sync_targets` | no |
| `sync_projects` | no |

#### Scenario: Explicit read-only hint wins

- **GIVEN** a tool `export_projects` whose annotations set `readOnlyHint` true
- **WHEN** the suggestion samples it
- **THEN** it is called
