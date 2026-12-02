# todo_connectors 不能再用 rebuildTable 重建

- 日期：2026-12-02
- 狀態：已知限制（未處理）

## 現象

`connector-param-options`（migration 1796195085）新增 `todo_connector_param_option_fetches`，以 FK 參照 `todo_connectors(id)`。`cmd/rdbms/migrate/files/rebuild.go` 的 `rebuildTable` 會拒絕重建被參照的表，因此：

- 新表 DDL 不能放進 `schema.sql`：新庫先跑 `schema.sql` 再重播舊 migration，1795295196 重建 `todo_connectors` 時會失敗。
- 之後任何要改 `todo_connectors` 結構（CHECK、欄位型別、刪欄）的 migration，都不能直接 `rebuildTable("todo_connectors")`。

## 之後要改 todo_connectors 時

照 `1795850875 moveLaunchSettings` 的多步重建模式：先把參照方（`todo_connector_param_option_fetches`、`todo_connector_param_options`、`todo_types` 的 FK、`todo_sync_links` 若有）去 FK 重建，再重建 `todo_connectors`，最後把參照方加回 FK；送 dev:dba 審。
