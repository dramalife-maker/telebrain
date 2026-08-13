## Context

設定頁已是四分類表單（`settings-ui-without-yaml` 已進主 spec）。Tauri 視窗只 navigate 到 `http://127.0.0.1:<port>/settings`。tray 另有「開啟 log 目錄」。沒有 runtime 健康 API；tray 模式 log 寫在設定檔旁 `logs/` 的 daily `telebrain.log.YYYY-MM-DD`，前景模式只寫 stdout。

`supervise` 已能區分設定模式與完整 runtime；設定模式 listener 目前只掛 settings 路由。

## Goals / Non-Goals

**Goals:**

- 同一視窗左邊三個工具：狀態、紀錄、設定
- 設定工具內沿用四分類；儲存／套用仍整份、只在設定工具顯示
- 狀態只顯示設定模式 vs 完整服務運行中，加上設定模式原因
- 紀錄顯示當日 log 尾端；前景模式給「紀錄在終端機」提示
- setup 自動彈出停在設定；正常 tray 開窗停在狀態
- `/settings` 仍能開並顯示設定工具

**Non-Goals:**

- 不引入 SPA／npm／Tauri IPC；仍內嵌 HTML + loopback REST
- 不做 Telegram／大腦／排程各自心跳燈
- 不拿掉 tray「開啟設定檔」「開啟 log 目錄」
- 不做 log 搜尋、過濾、多日切換、SSE
- 不把 `src/settings` 改名；狀態／紀錄 API 掛在同一 router
- 不改 macOS／Linux

## Decisions

### 單一 app 殼 HTML，view 用 query

`GET /` 與 `GET /settings` 回同一份內嵌 HTML。前端讀 `?view=`：`status`／`logs`／`settings`（預設：路徑 `/settings` 視為 `settings`，其餘視為 `status`）。左邊外層三鈕切換 view（可 `history.replaceState` 同步 query）。設定工具內才顯示聊天／大腦／Agent／系統。

否決：三個獨立 HTML——nav 會重複、狀態會漂移。

### 狀態 API 只反映 supervise 模式

`SettingsState` 增加 `runtime: Arc<Mutex<RuntimeStatus>>`，`mode` 為 `setup` | `running`，`reason` 為設定模式原因（運行中為 null）。`run_setup_mode` 寫入 setup；`App::run` 在 `on_settings_ready` 時寫入 running。`GET /api/status` 回該快照。頁面每幾秒輪詢僅在狀態工具可見時。

否決：從 JoinHandle 推三個服務燈——現有 task 沒有獨立 liveness 介面，畫出來會是假狀態。

### 紀錄讀當日檔尾，不跟 tracing 訂閱

`GET /api/logs` 從 `config_path` 的父目錄 `logs/` 找今日 `telebrain.log.YYYY-MM-DD`（與 `tracing_appender::rolling::daily(..., "telebrain.log")` 相同命名）。回傳檔案最後 64KiB 的 UTF-8（無效位元組取代），`source: "file"`。檔不存在：`source: "none"`、`text: ""`、`notice` 說明尚無紀錄或前景模式紀錄在終端機（無 `logs/` 目錄視為前景）。前端在紀錄工具可見時每 3 秒重抓，用 `<pre>` 顯示並維持接近底部則自動捲到底。

否決：SSE／把 tracing layer 接到 WebView——第一版檔案尾端足夠，且 setup／正常模式同一讀法。

### 開窗 URL 依模式帶 view

把目前存完整 `/settings` 的共享 URL 改為帶 view 的 app 殼 URL：設定模式 `http://127.0.0.1:<ephemeral>/?view=settings`；正常模式 MCP 就緒後 `http://127.0.0.1:<port>/?view=status`。tray「開啟設定頁」與 setup 自動彈出都讀這份 URL，不在 tray 端判斷 view。視窗標題改「telebrain」；Tauri window label 仍可用 `settings` 以免改 manage 邏輯。選單文案改「開啟視窗」。

### 設定模式 listener 也掛 app 殼

`run_setup_mode` 的 router 與正常模式相同掛法：`/`、`/settings`、`/api/status`、`/api/logs`、既有 `/settings/api/*`。same-origin guard 罩全部。否則 setup 時狀態／紀錄會 404。

## Implementation Contract

**行為**

- 正常 tray 開窗：狀態工具，文案為完整服務運行中。
- setup／fresh install 自動開窗：設定工具，四分類可用。
- 切到紀錄：看到當日 log 尾或「尚無紀錄／紀錄在終端機」。
- 瀏覽器開 `/settings`：設定工具，API 仍同 origin。

**介面**

`GET /api/status`：

```
{ "ok": true, "mode": "setup" | "running", "reason": null | "<string>" }
```

`GET /api/logs`：

```
{ "ok": true, "source": "file" | "none", "notice": null | "<string>", "text": "<string>" }
```

`RuntimeStatus { mode, reason }` 由 supervise 寫入、handler 讀取。

**失敗模式**

- log 檔讀取 IO 錯誤：200 + `source: "none"` + notice，不 500 拆頁。
- 跨源請求：既有 403。
- 視窗建立失敗：既有 tray fallback。

**驗收方式**

- 單元測試：setup 時 status 為 setup；running 為 running；logs 有檔回傳尾端、無檔 source none；`PAGE_HTML` 含三個工具標籤；`GET /` 與 `GET /settings` 皆 HTML。
- 手動：tray 正常開窗看狀態；停掉設定進 setup 看自動停在設定；紀錄頁能看到今日 log 新行（等輪詢）。

**範圍邊界**

- In scope：app 殼 HTML、status／logs API、SettingsState runtime、supervise 寫入、setup router、tray 開窗 URL／標題／選單文案、測試。
- Out of scope：子系統心跳、log 進階 UI、拿掉 tray 開檔／開目錄、Tauri IPC、模組改名。

## Risks / Trade-offs

- [風險] 設定模式 reason 字串可能仍含檔案路徑 → 本 change 不改既有 reason 文案；狀態頁 chrome 自己不新增 yaml／編輯器字樣。
- [風險] daily log 檔名跨日切換 → 只讀「今天」；午夜後舊檔不顯示，可接受。
- [風險] 64KiB 截斷可能切在非 UTF-8 邊界 → 用 lossy UTF-8。
- [風險] 兩層 nav 在窄窗擁擠 → 外層固定約 88px，內層四分類維持現況。

## Migration Plan

無需資料遷移。舊書籤 `/settings` 仍進設定工具。回退：還原只 serve `/settings` 的頁面與 tray URL。

## Open Questions

（無）

