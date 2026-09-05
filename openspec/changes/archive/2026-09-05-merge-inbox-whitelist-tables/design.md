## Context

Inbox whitelist chat ids are currently persisted in two structurally identical SQLite tables, `inbox_dm_whitelist` and `inbox_group_whitelist`, each `chat_id INTEGER PRIMARY KEY`. `src/db/store.rs::fetch_inbox_whitelist(pool, table)` dispatches on a table-name string, and `save()` does two separate delete-then-reinsert passes. The project has no versioned migration framework; existing schema evolution follows an ad-hoc pattern in `src/db/store.rs` that checks whether a column/table exists at startup and adds/backfills it if missing (see the `既有沒有_enabled_欄位的_db_檔會自動補上` style tests).

Telegram chat id namespaces do not overlap: group/channel chat ids are negative, DM chat ids are positive, so a single `chat_id` value can only legitimately belong to one kind.

## Goals / Non-Goals

**Goals:**

- Replace the two whitelist tables with a single `inbox_whitelist` table distinguished by a `kind` column.
- Migrate existing data from the legacy tables automatically on startup, then drop the legacy tables.
- Fail loudly (not silently) if legacy data is inconsistent (same chat id under both kinds).

**Non-Goals:**

- Changing `InboxConfig.dm_whitelist` / `InboxConfig.group_whitelist` (both remain separate `Vec<i64>` fields).
- Changing `src/inbox/whitelist.rs::is_whitelisted()` or its `ChatKind` enum's public shape.
- Changing the Settings UI (`src/settings/page.html`), which keeps its two separate whitelist input fields.
- Introducing a versioned migration framework.

## Decisions

### Single table keyed by chat_id with a kind column

`inbox_whitelist(chat_id INTEGER PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('dm','group')))`. The primary key is `chat_id` alone (not a composite of `chat_id, kind`), because the two namespaces never overlap in practice — a composite key would permit a state (`chat_id` present as both `dm` and `group`) that should never legitimately exist. `kind` is stored as lowercase TEXT rather than an integer code: the table holds at most a handful of rows, so the storage cost of TEXT is irrelevant, and TEXT keeps ad-hoc DB inspection during debugging self-explanatory.

### Ad-hoc startup migration, not a schema-version framework

Consistent with the project's existing column-migration pattern in `src/db/store.rs`, add a startup check: if `inbox_dm_whitelist` or `inbox_group_whitelist` exists as a table, copy its rows into `inbox_whitelist` with the corresponding `kind`, then `DROP TABLE` both legacy tables. `src/db/schema.sql` is updated to only declare `inbox_whitelist`; the legacy `CREATE TABLE IF NOT EXISTS` statements for the two old tables are removed entirely once the migration path exists, since `CREATE TABLE IF NOT EXISTS` would otherwise silently recreate them on every fresh connection.

### Conflicting legacy rows fail startup instead of being silently resolved

If a chat id is found in both `inbox_dm_whitelist` and `inbox_group_whitelist` during migration, this can only be the result of manually edited or corrupted data — the application never writes to both tables for the same chat id. Rather than picking a winner (e.g. last-write-wins via `INSERT OR REPLACE`), the migration step returns an error identifying the conflicting chat id and aborts before any `DROP TABLE` runs, leaving the legacy tables untouched for manual inspection.

### `store.rs` read/write path keyed by `kind`

`fetch_inbox_whitelist(pool, table: &str)` becomes `fetch_inbox_whitelist(pool, kind: &str)`, querying `SELECT chat_id FROM inbox_whitelist WHERE kind = ? ORDER BY chat_id`. `save()` replaces its two delete-then-reinsert passes over the legacy tables with two `DELETE FROM inbox_whitelist WHERE kind = ?` + insert passes (one for `'dm'`, one for `'group'`), so the existing `InboxConfig.dm_whitelist` / `group_whitelist` round-trip is unaffected.

## Implementation Contract

**Behavior**: On every database open (`load()` / the store's connect path), if either legacy table exists, its rows are moved into `inbox_whitelist` and the legacy table(s) are dropped, before any other settings are read. This is transparent to callers of `load()`/`save()` — `InboxConfig.dm_whitelist`/`group_whitelist` continue to round-trip exactly as before.

**Data shape**: New table `inbox_whitelist(chat_id INTEGER PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('dm','group')))`. Legacy tables `inbox_dm_whitelist(chat_id INTEGER PRIMARY KEY)` and `inbox_group_whitelist(chat_id INTEGER PRIMARY KEY)` no longer appear in `schema.sql` after this change.

**Failure mode**: If the same `chat_id` appears in both legacy tables, the migration step returns an `sqlx::Error`-compatible error (or an equivalent typed error surfaced through the store's existing error path) that names the conflicting chat id. Store initialization SHALL fail — the process SHALL NOT start with an inconsistent whitelist — and neither legacy table is dropped in this case.

**Acceptance criteria**:
- A test seeds a temp DB with the legacy tables populated (including via direct `sqlx::query` against `inbox_dm_whitelist`/`inbox_group_whitelist`), opens the store, and asserts: `inbox_whitelist` contains the union of both legacy tables' rows with correct `kind` values, and both legacy tables no longer exist (`sqlite_master` lookup).
- A test seeds a temp DB with the same chat id in both legacy tables, opens the store, and asserts the open call returns an error mentioning that chat id, and that both legacy tables still exist afterward.
- The existing round-trip test for `dm_whitelist`/`group_whitelist` in `src/db/store.rs` (`inbox_digest_時刻與白名單往返`) continues to pass unmodified in its assertions (only its setup, if any, needs adjusting for the new table).
- The existing schema-presence test that checks for `inbox_dm_whitelist`/`inbox_group_whitelist` in `sqlite_master` is updated to instead check for `inbox_whitelist`.

**Scope boundaries**: In scope — `src/db/schema.sql`, `src/db/store.rs` (fetch/save functions and the new migration function), and their existing tests. Out of scope — `src/config.rs` (`InboxConfig` struct shape), `src/inbox/whitelist.rs`, `src/settings/page.html`, and any other consumer of `InboxConfig.dm_whitelist`/`group_whitelist`.

## Risks / Trade-offs

- [Risk] A database with legacy whitelist data that also somehow has conflicting rows will fail to start after this change ships, where it previously started fine (each legacy table was read independently, so a conflict was never detectable). → Mitigation: the error message names the conflicting chat id so an operator can manually delete the bad row from one of the legacy tables and restart; this is an explicit, actionable failure rather than a silent data-loss path.
- [Risk] Dropping the legacy tables is irreversible within the same migration run. → Mitigation: the drop only happens after the conflict check passes and the copy succeeds inside the same migration step; if the process crashes between copy and drop, the legacy tables (now redundant but harmless) simply get migrated again on the next startup, which is idempotent since the copy target already has the rows (subsequent runs should treat legacy tables as already-migrated/empty-equivalent or use `INSERT OR IGNORE`-style idempotency for the copy step itself).

