## 1. UserDataStore 管理員 API（design：userdata 補 update 與管理員列表／刪除）

- [x] 1.1 實作 `UserDataStore::update_memory(id, content)`：trim 後空字串／超過 `MEMORY_MAX_CHARS` 拒絕且表不變；成功只改 content、不改 chat_id／thread；未知 id 回 NotFound。驗證：單元測試涵蓋成功、空、過長、不存在。
- [x] 1.2 實作 `UserDataStore::list_all_memories()`：回傳全部列、`ORDER BY id`、不分 scope。驗證：單元測試寫入全域 + 不同 chat／thread 後列表含全部。
- [x] 1.3 實作 `UserDataStore::remove_memory_by_id(id)`：可刪任意列（含全域）；未知 id 回 false。既有 `remove_memory` scope 規則不變。驗證：單元測試刪全域與指定 scope 列；既有 remove_memory 測試仍過。

## 2. Settings 掛 Store 與 REST（design：REST 形狀）

- [x] 2.1 `SettingsState` 增加 `store: Option<Arc<Store>>`；正常模式建 router 傳 `Some`、設定模式傳 `None`（對應 design「Store 掛進 SettingsState，設定模式可為空」）。驗證：無 store 時記憶 API 回 503；有 store 時可進入 CRUD。
- [x] 2.2 實作 `GET /api/memories`：回 `{ ok, memories: [{ id, content, chat_id, message_thread_id, is_global }] }`；無 store 503。滿足「Desktop admin can list and delete any memory」的列表契約。驗證：HTTP 測試有／無 store。
- [x] 2.3 實作 `POST /api/memories`：body `{ content, chat_id?, message_thread_id? }`（皆省略／null＝全域）；沿用字數與每 scope 筆數上限；成功 `{ ok, id }`；驗證失敗 400。驗證：HTTP 測試新增全域與指定 scope、空／過長／達上限 400。
- [x] 2.4 實作 `PUT /api/memories/:id`：body `{ content }`；只改文字、不改範圍；成功 `{ ok: true }`；未知 id 404；驗證失敗 400。滿足「Memory content can be updated in place」。驗證：HTTP 測試成功、空／過長、404。
- [x] 2.5 實作 `DELETE /api/memories/:id`：成功 `{ ok: true }`；未知 id 404；無 store 503。驗證：HTTP 測試刪除與 404。

## 3. 記憶工具 UI

- [x] 3.1 左欄工具順序改為狀態／紀錄／記憶／設定，並支援 `?view=memory` 直達（「左欄第四工具「記憶」」與「App-level tools」）。驗證：`PAGE_HTML` 含四工具與記憶 view；手動或測試斷言導覽順序。
- [x] 3.2 實作記憶工具 UI：列表顯示 id、範圍標籤、content；新增（全域或 chat／thread）；就地改文字後 PUT；刪除前確認；無 store 顯示「服務未就緒，無法管理記憶」；操作後重抓列表、不輪詢（「Desktop memory management tool」與 design「記憶工具 UI」）。驗證：`PAGE_HTML` 呼叫 `/api/memories`；手動 tray 開記憶工具改一筆後 `/remember list` 對得上。

