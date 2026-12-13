## Context

- 斜線指令在 `services/conversation/service.go` 的 `route` 只接受管理員（`chat.admin_id`）送出的；其他人的斜線指令記 warn 後丟棄、不回覆。同事群組的訊息走 `services/coworker`，不會進到這裡。指令解析在 `domain/command`，執行在 `services/conversation/commands.go`。
- 外部入口每個請求都查資料庫確認 `mcp_clients.enabled`（external-mcp-gateway design「Gateway 檢查順序」），所以改 `enabled` 下一個請求就生效，不需重啟。
- migration 1797300000 尚未包含在任何 tag，正式環境未執行。

## Goals / Non-Goals

**Goals:**

- 擁有者在 Telegram 傳 `/lockdown`，所有使用中的外部 AI 立刻暫停。
- 恢復只能在設定頁，一鍵恢復被緊急暫停的那幾個。

**Non-Goals:**

- Telegram 恢復指令（`/unlock`）：不做，帳號被盜時不能被用來開門。
- 關掉入口 listener 或改 `mcp_gateway.enabled`：不做，需要重啟。
- 異常自動通知或自動 lockdown：另案。
- 「鎖定狀態」阻擋設定頁個別開啟：不做。

## Decisions

### lockdown_at 欄位

dev:dba 審過（APPROVE WITH CHANGES，已併入）。直接修改未發布的 `1797300000_create_mcp_gateway_tables.go` 與 `schema.sql`，`mcp_clients` 加：

```sql
  lockdown_at  TEXT,
  ...
  CHECK (lockdown_at IS NULL OR enabled = 0)
```

`lockdown_at` 為 NULL 表示不是被緊急暫停的；格式 `YYYY-MM-DD HH:MM:SS+08:00`。已執行過舊版 1797300000 的暫存／開發資料庫要刪掉重建。`mcpclient.Client` 與 repository 的 SELECT 欄位加上 `LockdownAt`；認證仍只看 `enabled`。

### 指令 /lockdown

`domain/command` 新增 `KindLockdown`（`/lockdown`，帶參數時回用法 `用法：/lockdown`）。執行：

```sql
UPDATE mcp_clients SET enabled = 0, lockdown_at = ? WHERE enabled = 1;
```

單一 UPDATE，暫停筆數 = RowsAffected。已被標記的 AI 不會被重複標記，第二次 `/lockdown` 保留先前的時間。回覆：

- 筆數 > 0：「已暫停 N 個外部 AI，它們的鑰匙立刻失效。要恢復請到電腦上的設定頁「外部 AI 連線」。」
- 筆數 = 0：「目前沒有使用中的外部 AI。」
- 資料庫錯誤：「緊急暫停失敗：<原因>。請到電腦上的設定頁手動暫停。」

紀錄一行 warn `external ai lockdown`（筆數）。`/lockdown` 不列入 `usage.txt`。

### 設定頁恢復

- `GET /settings/api/mcp-clients` 的回應加 `lockdown_at`（`MAX(lockdown_at)`，沒有為 null）與每個 client 的 `lockdown_at`。
- `POST /settings/api/mcp-clients/lockdown/restore`：`UPDATE mcp_clients SET enabled = 1, lockdown_at = NULL WHERE lockdown_at IS NOT NULL;`，回恢復筆數；重複按回 0、不是錯誤。
- `POST /settings/api/mcp-clients/lockdown/dismiss`：`UPDATE mcp_clients SET lockdown_at = NULL WHERE lockdown_at IS NOT NULL;`。
- 個別開啟（既有 PATCH `enabled: true`）改為 `SET enabled = 1, lockdown_at = NULL`；個別暫停不動標記。
- 「外部 AI 連線」頁：有 `lockdown_at` 時，狀態卡上方顯示橫幅「已用 /lockdown 緊急暫停（最近一次 <本地時間>）」，按鈕「恢復剛才暫停的 AI」（`#i-refresh`）與「知道了」（`#i-check`）；被標記的 AI 卡片顯示「緊急暫停」。狀態卡下方固定一行小字：「緊急時在 Telegram 傳 /lockdown，所有外部 AI 立刻暫停。」

## Implementation Contract

- 行為：管理員送 `/lockdown` 後，原本使用中的 AI 下一個請求得到 401；設定頁看到橫幅，按恢復後那幾個恢復使用、原本就暫停的維持暫停。
- 驗收：domain 解析測試、repository 測試（暫存資料庫：跳過已暫停、第二次保留時間、恢復不開原本暫停的、個別開啟清標記、違反 CHECK 的原始 UPDATE 失敗）、commands 測試、controller 測試、前端測試。
- 範圍外：Non-Goals 所列。

## Risks / Trade-offs

- [Telegram 帳號被盜] → 對方只能關不能開。
- [資料庫寫入失敗時 lockdown 沒生效] → 回覆明確寫失敗，請擁有者改用其他方式（設定頁、`tailscale funnel reset`）。
