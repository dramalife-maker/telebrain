## Context

長期記憶存在 sqlite `memories`，經 `UserDataStore` 的 `add_memory`／`list_memories`／`remove_memory` 操作。Telegram `/remember` 與 MCP `memory_*` 都是 scope 視角（可見＝全域 + 當下 chat/thread）。沒有更新 content 的 API。桌面殼左欄目前三工具（狀態／紀錄／設定），API 掛在 settings router、loopback、same-origin。`SettingsState` 目前沒有 Store；正常模式有 `App.store`，設定模式通常沒開完整 DB。

## Goals / Non-Goals

**Goals:**

- 桌面可列表、新增、刪除、就地改文字
- 管理員列表看全部列；編輯只改 content
- 沿用 800 字／每 scope 100 筆上限
- 與既有 `/remember`／MCP 共用同一表

**Non-Goals:**

- 不透過桌面改 scope（要換範圍就刪除重加）
- 不把 MCP `memory_add` 改成可寫全域
- 不做搜尋／分頁／匯出（列表可接受百筆級）
- 不引入 Tauri IPC／前端框架
- 不改記憶注入 brain briefing 的邏輯

## Decisions

### 左欄第四工具「記憶」

`desktop-app-shell` 工具順序：狀態、紀錄、記憶、設定。`?view=memory` 可直達。儲存／套用仍只在設定工具。

### Store 掛進 SettingsState，設定模式可為空

`SettingsState` 增加 `store: Option<Arc<Store>>`。正常模式 `App::run` 建 router 時傳入 `Some(app.store.clone())`。設定模式傳 `None`。記憶 API 在 `None` 時回 503 與中文提示；UI 顯示「服務未就緒，無法管理記憶」。

否決：每次請求從 config 路徑臨時 `Store::connect`——連線成本與生命週期不清；正常模式已有連線。

### userdata 補 update 與管理員列表／刪除

- `update_memory(id, content) -> Result<(), MemoryUpdateError>`：trim、空／過長拒絕；不改 chat_id／thread；不存在回 NotFound。
- `list_all_memories() -> Vec<MemoryRow>`：`ORDER BY id`，不分 scope。
- `remove_memory_by_id(id) -> bool`：桌面管理員刪任意列（含全域）。既有 `remove_memory` 的 scope 規則不動，給 slash／MCP 用。

### REST 形狀

掛在 settings router、same-origin：

- `GET /api/memories` → `{ ok, memories: [{ id, content, chat_id, message_thread_id, is_global }] }`
- `POST /api/memories` → body `{ content, chat_id?, message_thread_id? }`（皆省略／null＝全域）；成功 `{ ok, id }`
- `PUT /api/memories/:id` → `{ content }`；成功 `{ ok: true }`
- `DELETE /api/memories/:id` → `{ ok: true }` 或 404

驗證失敗 400；無 store 503。

### 記憶工具 UI

列表顯示 id、範圍標籤（全域或 chat／thread）、content 預覽。點列可編輯 textarea 後儲存。新增表單：content + 全域勾選或 chat_id／thread_id。刪除需確認。不輪詢（手動重新整理或操作後重抓）。

## Implementation Contract

**行為**

- 完整 runtime：開記憶工具可見全部列；可新增全域／指定 scope、改文字、刪除。
- 設定模式：記憶工具提示不可用；API 503。
- 改文字後 `/remember list`／brain list 看到新 content；scope 不變。

**介面**

如上 REST；`UserDataStore::{update_memory,list_all_memories,remove_memory_by_id}`。

**失敗模式**

- 空／過長／達上限：400，表不變更。
- 未知 id：404。
- 無 store：503。

**驗收方式**

- 單元：update 成功／空／過長／不存在；list_all 含多 scope；remove_by_id 可刪全域。
- HTTP 測試：CRUD round-trip；無 store 503。
- `PAGE_HTML` 含「記憶」工具與 `/api/memories`。
- 手動：tray 開記憶工具改一筆，Telegram `/remember list` 對得上。

**範圍邊界**

- In scope：userdata 三方法、settings state／handlers／page、main 傳 store、測試。
- Out of scope：MCP／slash 改行為、scope 遷移 UI、分頁搜尋。

## Risks / Trade-offs

- [風險] 管理員刪錯全域列 → 刪除確認；無軟刪。
- [風險] apply 重建時 store 換實例 → router 重建時換新 Arc，舊請求隨舊 listener 結束。
- [風險] 列表無分頁 → 上限每 scope 100，全表通常可接受。

## Migration Plan

無 schema 變更。回退：拿掉 UI／路由／新方法。

## Open Questions

（無）

