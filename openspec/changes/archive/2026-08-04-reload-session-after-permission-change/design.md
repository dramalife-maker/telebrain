## Context

大腦是長駐 ACP session：`Brain._ensure_session` 僅在 session 為空或超過 `session_reset_after_hours` 時重開並送 briefing。`/` 指令由 `commands.run` 同步解析、不進大腦；`App._route` 目前對指令只傳 projects DB connection，無法觸達 `Brain`。

`projects.writable` 本身在 worker 每次權限決策與 `project_list` / `dispatch` 讀庫時已是最新值；真正卡在使用者體驗的是大腦對話脈絡仍記得「剛被拒絕／專案唯讀」。issue #1 要的是一則指令立刻重載 session，而非重啟程序或關掉 Telegram 對話。

## Goals / Non-Goals

**Goals:**

- 提供 slash 指令立即關閉並重開大腦 session（含新 briefing）
- 指令確定性解析、不經模型
- 回覆清楚；`/help` 與 README 可發現

**Non-Goals:**

- 不在 `/project writable` 成功後自動重載（避免未預期清空對話）
- 不重載進行中或可 resume 的 worker session
- 不改 ACP permission mode、Telegram ACL、MCP allowlist
- 不改 `session_reset_after_hours` 語意

## Decisions

### 指令名稱用 `/reload`

採用單一動詞 `/reload`（群組可帶 `@bot` 後綴，沿用現有 verb 正規化）。也接受別名 `/session reload` 作為可選；本 change 最低要求是 `/reload`。

Alternatives: `/session new`（較長）、掛在 `/project` 下（把「重載對話」與專案 CRUD 綁在一起，語意不對）。

### 路由層處理重載，不把 Brain 塞進 `commands.run`

`commands.run` 維持純同步、只碰 projects DB。`App._route` 在辨識為 `/reload` 時呼叫 `Brain` 的重載 API，再把結果字串回 Telegram。解析可放在 `commands`（例如回傳結構化結果或先辨識 verb），執行副作用留在 `App`／`Brain`。

Alternatives: 讓 `commands.run` 接受可選 callback（耦合增高）；或新非同步 `commands.run_async`（對其他指令無益）。

### `Brain.reload_session` 走既有 lock 與 open 路徑

新增 `async def reload_session(self) -> str`（名稱可微調）：在 `_lock` 內 `aclose` 現行 session，清 `_opened_at`，再呼叫 `_ensure_session` 開新 session 並完成 briefing。成功回固定可測文案（例如含「已重載」）。與 `handle` 共用 lock，故不會與正在進行的大腦回覆並發撕 session。

若呼叫時尚無 session：等同首次 `_ensure_session`，仍回成功（冪等對使用者友善）。

### `/project writable` 成功回覆可提示 `/reload`

可選微調：writable 切換成功訊息附一句「若大腦還記得舊權限，打 /reload」。不自動執行。

## Implementation Contract

**Behavior**

- 使用者在允許的 chat 傳送 `/reload`（或 `/reload@BotName`）
- telebrain 關閉大腦現行 ACP session（若有），開啟新 session，重新送 briefing
- 使用者收到確認回覆；後續一般訊息走新 session
- `/reload` 不進大腦 prompt、不寫成使用者對話交大腦處理

**Interface**

- Slash：`/reload`；未知子參數時回用法或忽略多餘參數並仍重載（實作擇一並以測試釘死；建議：無參數成功，有多餘參數回短用法且不重載）
- `Brain.reload_session()` → `str` 確認訊息
- `commands` 能辨識 reload verb（供 `App._route` 分支或等效機制）
- `/help`／`USAGE` 含 `/reload` 一行說明

**Failure modes**

- 重開 session 拋錯：回覆錯誤摘要給使用者，大腦可處於無 session 狀態，下次 `handle` 再 `_ensure_session`
- 正在 `handle` 中：`/reload` 等待 lock（序列化），不強制中斷現行 prompt（本 change 不實作 cancel-then-reload）

**Acceptance criteria**

- 測試：`/reload` 被辨識為指令且不呼叫 `Brain.handle`
- 測試：呼叫重載 API 後舊 session 已 close、之後 `_ensure_session`／reload 取得新 session id（mock backend）
- 測試：`/help` 提到 `/reload`
- 手動：改 `/project writable` 後打 `/reload`，確認回覆成功且後續對話不再依賴舊脈絡

**Scope boundaries**

- In：大腦常駐 session 手動重載、指令與文件、測試
- Out：worker resume、自動重載、permission mode、排程觸發重載

## Risks / Trade-offs

- [重載清空大腦短期記憶] → 預期行為；文件與成功回覆說清楚
- [reload 與進行中 handle 排隊] → 使用者可能覺延迟；接受，避免撕開進行中 session；未來若要可加 cancel
- [誤以為 writable 變更本身需要重載才生效] → worker 權限本來就讀庫；提示文案寫「清大腦脈絡」而非「套用權限」

## Migration Plan

無需資料遷移。部署即生效。回滾：還原指令與 `Brain.reload_session` 相關變更。
