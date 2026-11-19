## Context

- 連接器存在 `todo_connectors`，參數範本 `create_args`／`update_args` 為 JSON 物件，由 `src/todo_sync/template.rs` 渲染，只認固定的待辦欄位佔位符；未知佔位符在儲存時被拒（`normalize_connector`，`src/db/todo_sync.rs`）。
- 待辦用哪個連接器由類型的 `connector_id` 決定，無類型時用 `todo_sync_settings` 的預設連接器（`todo-sync-connectors`「Connector routing configuration」）。
- 同步引擎（`src/todo_sync/engine.rs`）每輪渲染後呼叫外部工具，結果寫入 `todo_sync_links`（含 `last_error`）。
- 大腦經 MCP 的 `mytodo_add`／`mytodo_update` 建立與修改待辦，只知道類型名稱，不知道類型對應的連接器需要什麼。
- 「讓 AI 幫我填」（0205b31）回傳 `needs_input`，設定頁在範本旁標 `需要你填寫`。

## Goals / Non-Goals

**Goals：** 額外參數不寫死在範本；每筆待辦可有自己的值；大腦依類型說明主動問或自行填；缺值不送出不完整資料。

**Non-Goals：** 見 proposal。

## Decisions

### 參數定義存在連接器

`todo_connectors.params` 為 JSON 陣列（可為空，預設 `[]`），每項：
- `name`：`^[a-z][a-z0-9_]{0,31}$`，連接器內唯一。
- `label`：顯示名稱，修剪後 1–40 字。
- `description`：說明，最多 200 字，可空白。
- `required`：布林。
- `default`：字串或 null，最多 500 字。

每個連接器最多 10 個參數。違反任一規則時儲存回 400。參數定義隨既有連接器 API 讀寫（GET 回傳、POST／PATCH 接受 `params`；PATCH 未帶 `params` 時保留原值）。

### 範本引用：`{{param.<name>}}`

`{{param.<name>}}` 在 `create_args` 與 `update_args` 中都可使用，渲染規則與既有佔位符相同（整串為佔位符且值為空時渲染為 JSON null，嵌在較長字串中時渲染為空字串）。引用未定義的參數名稱視為未知佔位符，儲存時拒絕。刪除仍被範本引用的參數定義時，同樣因未知佔位符而拒絕儲存。

### 待辦參數值與取值順序

`todos.params` 為 JSON 物件（可為 null），鍵為參數名稱，值為文字（最多 500 字，最多 20 個鍵）。推送時，每個參數依序取：待辦值（非空白）→ 連接器 `default`（非 null 且非空白）→ 空白。待辦的參數值不受連接器限制；切換類型或連接器時，只會用到新連接器有定義的鍵，其餘鍵保留但不送出。

替代方案「每個連接器各存一份值」會讓切換類型時遺失資料、結構也較複雜，捨棄。

### 缺少必填參數時不推送

引擎渲染前檢查：連接器中任一 `required` 參數取值為空白時，不呼叫外部工具，在該待辦的 sync link 記 `last_error` = `缺少參數：<label1>、<label2>`，不建立外部紀錄、不改 `external_id`。下一輪會重新檢查，補上值後即正常推送。這筆不計為連線失敗（不影響該輪其他待辦）。

### 類型給大腦的說明

`todo_types.ai_instruction` 為文字（預設空字串，最多 1000 字），隨既有類型 API 讀寫（GET 回傳、PATCH 接受）。

### MCP：`mytodo_type_list` 與 `params`

- 新增 `mytodo_type_list`：回傳每個類型的 `name`、`instruction`、對應連接器的 `connector` 名稱（無則 null），以及該連接器的參數定義（`name`、`label`、`description`、`required`、`default`）。無類型待辦使用的預設連接器以一筆 `name` 為 null 的項目列出。
- `mytodo_add` 與 `mytodo_update` 新增選填 `params`（物件）。`mytodo_update` 傳入的鍵與既有值合併，值為空字串表示刪除該鍵。值超過長度或鍵數超過上限時回錯誤。不檢查鍵是否屬於某連接器。
- `mytodo_add` 的工具說明與預設 briefing 加一句：新增有類型的待辦前先呼叫 `mytodo_type_list`，依該類型的說明決定先詢問使用者或自行填入 `params`；必填參數沒有預設值又無法判斷時，先問使用者。
- `mytodo_list` 每筆附上已填的參數值。

### 設定頁與控制台

- 連接器編輯器新增「額外參數」區塊：逐列編輯名稱、顯示名稱、說明、必填勾選、預設值，可新增或刪除列，與連接器一起儲存。
- 類型設定的每個類型可展開編輯「給大腦的說明」（textarea，1000 字上限），失焦或按儲存即 PATCH。
- 控制台待辦編輯對話框：依該待辦當下類型解析出的連接器顯示參數欄位（label 為欄位名稱、必填加 `*`、預設值為 placeholder、description 為說明文字），儲存時一併送出 `params`。沒有連接器或連接器沒有參數時不顯示此區塊。控制台的待辦 API（`POST /api/todos`、`PATCH /api/todos/{id}`）接受 `params`，GET 回傳 `params`。

### AI 建議改回傳參數定義

`POST /api/todo-connectors/suggest` 的回應以 `params`（同上述定義，`default` 一律為 null）取代 `needs_input`，範本以 `{{param.<name>}}` 引用。驗證時把建議的 `params` 一併納入範本驗證。設定頁把 `params` 填入「額外參數」區塊（覆寫確認沿用既有對話框），並以醒目文字提示 `有 <n> 個必填參數沒有預設值，請填預設值或在類型說明中告訴大腦怎麼處理`。

## Implementation Contract

**In scope：** 上述三個欄位、連接器與類型 API、範本渲染、引擎缺值不推送、MCP 工具、設定頁兩處編輯、控制台待辦對話框欄位、AI 建議格式。

**驗收：**
- `cargo test --lib`：參數定義驗證（名稱格式、重複、上限、未知佔位符、刪除仍被引用的參數）；渲染取值順序（待辦值 > 預設 > 空白，含 null 規則）；引擎缺必填不呼叫外部、記 `last_error`、補值後下一輪推送；類型 `ai_instruction` 讀寫與長度；`mytodo_type_list` 輸出；`mytodo_add`／`mytodo_update` 的 `params` 寫入、合併與刪除；AI 建議回傳 `params` 並通過驗證、引用未定義參數時 502。
- `node scripts/test-control-panel.cjs`：連接器參數列可新增、編輯、儲存；類型說明可儲存；待辦對話框依連接器顯示參數欄位並送出；AI 填寫後參數區塊被填入並顯示必填提示。
- 既有測試不放寬斷言；改為 `params` 的 AI 建議相關測試依新規格更新期望。

**Out of scope：** 同步時等待使用者回答、參數型別驗證、參數加密。

## Risks / Trade-offs

- [大腦沒有先呼叫 `mytodo_type_list` 就建立待辦] → 缺必填時不推送並顯示原因，資料不會錯送；工具說明與 briefing 都提示先查。
- [參數值存在待辦上，切換連接器後舊鍵殘留] → 只送新連接器定義的鍵；殘留鍵無害，可在對話框外經 MCP 清除。
- [briefing 被使用者自訂過，不含新提示] → 工具說明本身也有提示。

## Migration Plan

啟動時以 `ensure_column` 補上三個欄位（`todo_connectors.params` 預設 `'[]'`、`todos.params` 可 null、`todo_types.ai_instruction` 預設 `''`），同步更新 `src/db/schema.sql`。上線前備份 `telebrain.db`、`-wal`、`-shm`。回滾：還原程式，新欄位舊程式忽略；但範本中若已使用 `{{param.x}}`，舊程式會把連接器視為含未知佔位符，回滾前需先移除這些佔位符。

## Open Questions

無。
