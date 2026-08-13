## Context

設定頁已能在設定檔存在且可解析時讀寫 `config.yaml`（secret 遮罩、驗證、套用並重啟）。缺檔或解析失敗時，`GET /settings/api/config` 回 `ok: false`，前端清空表單、停用儲存，並叫使用者用文字編輯器改檔。PUT 在原檔讀不到時其實已能寫新檔；`Config::save` 在目標不存在時也不做 `.bak`。缺口在 GET 與頁面，不是寫入路徑。

表單目前依 JSON 樹動態 render，標籤是欄位名，`allowed`／`agents` 是 map key，沒有新增列。不懂 YAML 的人即使看到表單也加不了群組。桌面視窗只是把 `/settings` 開在 WebView 裡，不另做 IPC。

## Goals / Non-Goals

**Goals:**

- 缺檔或讀不到時，設定頁仍顯示可填表單；儲存通過驗證後建立設定
- 同一張表單支援日後從 tray 再開來改
- 左邊四分類（聊天、大腦、Agent、系統）；中文標籤；允許的 chat 與 Agent 可新增／刪除
- 使用者可見文案不出現 YAML、設定檔路徑、文字編輯器、`__KEEP__`

**Non-Goals:**

- 不改成獨立 SPA／npm／Tauri IPC；仍是內嵌單檔 HTML + 同 origin REST
- 不做 first-run 只問必填的 wizard；四個分類都可進，第一次預設停在「聊天」
- 不拿掉 tray「開啟設定檔」（進階逃生門）；本 change 只改設定頁
- 不保留 YAML 註解；寫回仍正規化
- 不重做 Agent profile 進階欄位的圖形化說明（command／args／profile 仍是表單欄位，只是中文標籤）
- 不新增 MCP token 以外的 secret 遮罩

## Decisions

### GET 缺檔與讀不到時回傳範本

`GET /settings/api/config` 在 `Config::load` 成功時 `source: "file"`、`notice: null`、config 為遮罩後現值。檔案不存在或解析／讀取失敗時 `source: "template"`，config 為 `Config::first_run_template()`，`notice` 為短中文提示（缺檔：「尚未建立設定，填好後按儲存即可」；讀不到：「設定讀不到，填好後按儲存會建立新的設定」）。HTTP 仍 200，`ok` 一律 `true`（能給表單就算成功）。前端不再因 `ok === false` 拆掉表單。

否決：繼續 `ok: false` 另加 `config`——現有前端把 `ok` 當「能不能編」，改語意比較乾淨。

### first_run_template 用程式組預設、MCP token 用 uuid

`Config::first_run_template()` 放在 `config` 模組，不呼叫 `validate()`（允許空 token、空 allowed，讓使用者填完再被 PUT 擋下）。預設：`database` 為 `telebrain.db`；`chat.token` 空字串、`admin_id`／`group_id` 為 0、`allowed` 空 map；`mcp.host` `127.0.0.1`、`mcp.port` 8765、`mcp.token` 為 `uuid::Uuid::new_v4()` 的 hyphen-less 字串；`brain.agent` `claude-code`、`session_reset_after_hours` 6；`agents` 含一筆 `claude-code`（`command: claude-agent-acp`、`enabled: true`）；`scheduler`／`permissions` 用既有 Default。不內嵌 `config.example.yaml`（註解進不了 JSON，假 chat id 會誤導）。

每次 GET template 都新產 MCP token；尚未儲存就重新整理會換一組，可接受。

### 左邊四分類導覽、儲存套用仍整份

頁面改為左 nav 右內容，四個 `data-section`：`chat`（聊天）、`brain`（大腦）、`agents`（Agent）、`system`（系統：MCP、資料庫、排程、權限）。第一次載入顯示聊天。儲存／套用留在頁腳，送出整份 config，不按分類存。PUT 回逐欄位錯誤時，前端切到含該欄位的分類並標紅。不顯示設定檔路徑。token 已有值時顯示「已設定」，輸入框值仍是 `__KEEP__` 但不把該字串寫進說明文字。

### 中文標籤與可增刪清單

拿掉通用 JSON tree renderer。`allowed` 與 `agents` 改成列清單：每列可刪、底部可新增。`allowed` 為空時仍顯示一列空白列（chat id、user ids、是否要 mention、可選 topic），收集時略過 chat id 與 user ids 都空的列。`user_ids` 用「每行一個 id」或逗號分隔皆可，實作選逗號分隔以保持單列緊湊。Agent 列含名稱（map key）、command、args、model、enabled、profile、good_at。

### 文案不提 YAML

`page.html` 使用者可見字串不得包含 `yaml`、`YAML`、`config.yaml`、`config.example.yaml`、`文字編輯器`、`__KEEP__`。API `notice` 同樣遵守。`ConfigError::NotFound` 的 Display 仍可提 example 檔（給 log／CLI），但不得原樣進設定頁。

## Implementation Contract

**行為**

- 有合法設定：tray 開設定頁，四分類顯示現值；改完儲存／套用與今日相同（遮罩 token 保留、驗證失敗不寫檔、套用重建 runtime）。
- 無設定檔：setup mode 開設定頁，表單是範本，MCP token 已填、Telegram token 空，可新增允許的 chat；儲存寫出目標路徑；套用後進入完整 runtime。
- 設定讀不到：同上，但橫幅說明讀不到；原檔若仍存在，第一次成功儲存仍先複製為 `.bak` 再覆寫。
- 操作者不被要求開啟任何文字檔。

**介面**

`GET /settings/api/config` JSON：

```
{
  "ok": true,
  "path": "<config path>",
  "source": "file" | "template",
  "notice": null | "<operator-facing Chinese>",
  "config": { ... masked or template ... }
}
```

PUT／check-port／apply 形狀不變。`Config::first_run_template() -> Config` 為範本來源。

**失敗模式**

- PUT 驗證失敗：400、逐欄位 `errors`，不寫檔；頁面留在可編狀態並切到對應分類。
- 套用失敗：既有 apply 錯誤摘要，process 留在 setup mode。
- 視窗建立失敗：既有 tray fallback，不在本 change。

**驗收方式**

- 單元測試：缺檔 GET 為 `source=template`、非空 mcp.token、空 chat.token、含 `claude-code` agent；損壞檔 GET 為 template 且 `notice` 不含 yaml／編輯器；PUT 從缺檔路徑寫入成功；`PAGE_HTML` 含四個分類標籤且不含禁用文案。
- 手動：全新 `%APPDATA%\telebrain` 開 tray → 設定頁可填 → 儲存套用；改一筆 allowed 再套用。

**範圍邊界**

- In scope：`Config::first_run_template`、settings GET／頁面、相關測試。
- Out of scope：tray 選單項目、NSIS／打包、Tauri IPC、first-run wizard、YAML 註解保留。

## Risks / Trade-offs

- [風險] 通用 JSON renderer 改成手寫欄位後，新增 config 欄位要改 HTML → 接受；本頁本來就要給不懂 YAML 的人看，欄位映射是產品成本。
- [風險] template 的 `admin_id`／`group_id` 為 0，使用者沒改就儲存會驗證失敗 → 頁面用中文錯誤指出要填，不預填假 chat id。
- [風險] 空 allowed 列與「略過空白列」若實作錯，可能送出 `allowed: {}` → 測試覆蓋收集規則：一列填 chat id + user ids 則寫入；全空則 PUT 回 allowed 不得為空。
- [風險] GET template 每次換 MCP token，未存就重新整理會不一致 → 文件化可接受；存檔後改為 file source 不再重產。

## Migration Plan

無需遷移。已有合法設定檔的使用者走 `source: file`。缺檔使用者從 template 建立。回退：還原本 change 前的 GET `ok: false` 行為。

## Open Questions

（無）

