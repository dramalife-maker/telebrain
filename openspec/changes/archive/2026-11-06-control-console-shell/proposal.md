## Why

控制台目前以設定為中心：預設進「設定 > 聊天」，8 項工具平鋪，全域看不到 bot 與大腦狀態。操作者希望它成為每天打開的個人總覽，因此要先換掉外殼；這是四批改版的第 1 批，後續的待辦、月曆與收件匣都建立在這個外殼上。

## What Changes

- **BREAKING（導覽）**：頂層導覽由 8 項改為 4 項：總覽、排程、資料、設定。行事曆與收件匣分別隨第 2、3 批加入，本批不放空頁。
- 新增「總覽」工具並作為 `/` 預設頁，內容沿用現有狀態資料；尚無已存設定時改進簡易設定。
- 新增「資料」工具，以子分頁容納記憶、專案、對話紀錄。
- 日誌移入設定子分頁；設定內「收件匣」改名「收件匣規則」。
- 新增常駐狀態區：顯示 bot 運行模式與設定變更狀態。
- 新增頂部列：顯示主場 session 實際使用的大腦 agent 與模型，點擊前往「設定 > 大腦」；另有當頁主要動作區，本批由設定頁的儲存與套用使用。
- 新增 `GET /api/brain`。
- **BREAKING（網頁）**：移除範本頁與「從範本開始」入口；範本的 HTTP API 保留。
- 導覽狀態寫入網址（`view`、`section`），舊的 `?view=` 網址仍可開啟並導向新位置。

## Capabilities

### New Capabilities

- `control-console-shell`: 控制台外殼，包含總覽預設頁、資料工具、常駐狀態區、頂部大腦指示與舊網址相容。

### Modified Capabilities

- `desktop-app-shell`: 頂層工具由 8 項改為 4 項，狀態頁併入總覽，日誌與記憶改由新位置進入。
- `settings-web-ui`: 設定子分頁加入日誌，收件匣改名收件匣規則，儲存與套用移到頂部列。
- `control-panel-usability`: 「8 項工具皆可進入」改為新導覽結構下的可及性要求。
- `schedule-templates`: 移除桌面範本瀏覽工具。

## Impact

- 程式碼：`src/settings/page.html`、`src/settings/handlers.rs`、`src/settings/tests.rs`。
- API：新增 `GET /api/brain`；既有 API 不變。
- 相依：無新增套件。
- 外部行為：桌面視窗與系統匣開啟的 `?view=status`、`?view=settings` 網址維持可用，`src/main.rs` 與 `src/tray/mod.rs` 不需修改。
