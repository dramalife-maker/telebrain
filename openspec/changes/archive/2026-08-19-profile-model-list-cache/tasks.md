## 1. Schema、seeder、快取讀寫

- [x] 1.1 寫失敗測試：`Store::connect` 後 `claude-code` 有 seed 列含 `haiku`／`sonnet`／`opus`／`fable` 與設計列出的完整 id（Requirement「SQLite caches profile model lists」；Decision「sqlite 表 agent_models」「Seeder 在開庫時跑」）。驗證：`cargo test` 該測試失敗。
- [x] 1.2 寫失敗測試：seeder 再跑會換成新的 seed 清單且不刪 `source=cli` 列；CLI 刷新失敗時既有 cli 列仍在。驗證：測試失敗。
- [x] 1.3 在 `schema.sql` 建 `agent_models`，開庫後跑 seeder（只重建 seed 列）。驗證：1.1、1.2 通過。

## 2. Profile list_models

- [x] 2.1 寫失敗測試：kiro／cursor 對假 command 輸出 parse 出 id；claude-code 不依賴 list CLI 且含 seeder id（Requirement「Profile owns model list」；Decision「Profile 實作 list_models」）。驗證：測試失敗。
- [x] 2.2 四個 profile 實作 `list_models`；codex 走 `debug models`，失敗回 Err。驗證：2.1 通過。

## 3. REST 與刷新

- [x] 3.1 寫失敗測試：有 store 時 `GET /api/models?profile=claude-code` 回 seed 列；無 store 503；未知 profile 4xx（Requirement「Model list API is loopback REST」；Decision「刷新策略」）。驗證：settings HTTP 測試失敗。
- [x] 3.2 寫失敗測試：CLI profile 快取為空時 GET 會嘗試刷新；`refresh=1` 成功覆寫 cli 列、失敗保留舊列並帶 `notice`。驗證：測試失敗。
- [x] 3.3 掛 `GET /api/models`，讀 sqlite、必要時呼叫 `list_models` 寫回。驗證：3.1、3.2 通過。

## 4. 桌面模型欄

- [x] 4.1 寫失敗測試：`PAGE_HTML` 含 `/api/models`，Agent／大腦模型欄改為 selector 而非純手打（Requirement「Model fields use the cached profile list」；Decision「桌面模型欄」）。驗證：`cargo test page_html` 或新增斷言失敗。
- [x] 4.2 依列上的 profile（大腦依大腦 agent 的 profile）拉清單；空白＝預設；現值不在清單也保留；API 不可用退回文字框。驗證：4.1 通過。
