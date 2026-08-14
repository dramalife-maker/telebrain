## Context

`GET /api/status` 回 `ok`／`mode`／`reason`。狀態頁只顯示「服務運行中」或「設定模式」加 reason 原文。沒有版本、沒有運行時間。`Cargo.toml` 的 `version` 可經 `env!("CARGO_PKG_VERSION")` 讀取。`RuntimeStatus` 不帶時鐘；`SettingsState` 在 setup／正常模式建立時可掛一個 `started_at: Instant`。

## Goals / Non-Goals

**Goals:**

- 狀態 API／頁面顯示版本與已運行多久
- 設定模式原因以標籤清楚呈現
- 仍只分 setup／running，不畫子系統燈

**Non-Goals:**

- 不做 Telegram／大腦／排程各自心跳
- 不改 log 工具、設定表單
- 不做自動更新／檢查新版本
- 不顯示設定檔路徑（維持設定頁「不秀路徑」產品方向；狀態頁也不秀）
- 不重寫 setup 的 reason 產生邏輯（可只做顯示層標籤）；若 reason 含 yaml／檔名，本 change 不強制改字串來源

## Decisions

### version 用 CARGO_PKG_VERSION

`get_status` 每次回 `version: env!("CARGO_PKG_VERSION")`。與 `tauri.conf.json`／Cargo 應保持同一版；本 change 不自動同步兩個檔，只讀 Cargo。

### uptime 用 SettingsState 的 Instant

建立 `SettingsState` 時（或 supervise 共用的 `Arc`）記錄 `started_at: Instant`。`uptime_seconds` = `started_at.elapsed().as_secs()`。setup → apply → running 同一 process 不重置（反映 process 壽命）。若重建 SettingsState，以該次 listener／state 建立為準。

否決：只在 `running()` 時開始計——setup 卡住也要能看「卡了多久」。

### 狀態頁版面：定義列，不做儀表板

狀態工具顯示：

- 狀態：服務運行中／設定模式
- 版本：`x.y.z`
- 已運行：人類可讀（例如「3 分 12 秒」；滿一小時顯示小時）
- 原因：僅 `mode === setup` 且有 reason 時顯示

不新增圖表、不新增「重新整理」鈕（既有輪詢即可）。

## Implementation Contract

**行為**

- 正常運行：狀態頁可見版本與遞增的已運行時間，無原因列。
- 設定模式：另見原因文字；版本與 uptime 仍顯示。

**介面**

`GET /api/status`：

```
{
  "ok": true,
  "mode": "setup" | "running",
  "reason": null | "<string>",
  "version": "<semver from Cargo>",
  "uptime_seconds": <u64>
}
```

**失敗模式**

- 與今日相同；欄位一律在 200 JSON 內，不另開錯誤形狀。

**驗收方式**

- 單元測試：running／setup 回應含 `version == CARGO_PKG_VERSION`、`uptime_seconds` 為數字且 sleep 後可增加（或至少 >= 0）；`PAGE_HTML` 含版本／已運行相關 id 或標籤。
- 手動：開狀態頁對照 Cargo 版本；等數秒看已運行增加。

**範圍邊界**

- In scope：status API、SettingsState 時鐘、狀態頁 HTML／JS、測試。
- Out of scope：子系統燈、更新檢查、路徑顯示、reason 文案全面改寫。

## Risks / Trade-offs

- [風險] Cargo 與 tauri.conf version 漂移 → 狀態顯示 Cargo；發版流程既有 skill 應同步，本 change 不修。
- [風險] Instant 在測試裡難斷言精確秒數 → 測型別與單調不減／>=0 即可。

## Migration Plan

舊客戶端忽略新欄位仍可用。回退：拿掉欄位與 UI 列。

## Open Questions

（無）

