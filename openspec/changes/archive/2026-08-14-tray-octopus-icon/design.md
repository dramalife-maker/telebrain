## Context

`build_tray` 目前呼叫 `placeholder_icon()`，畫 32×32 純色藍方塊。`tauri.conf.json` 的 `bundle.icon` 與 NSIS `installerIcon` 已指向 `assets/icon.ico`（章魚），`tauri_build::build()` 會把該圖嵌進執行檔為預設 window icon。Tauri 文件建議 tray 用 `app.default_window_icon().unwrap().clone()`。

## Goals / Non-Goals

**Goals:**

- tray 通知區顯示與 exe／installer 相同的章魚圖示
- 刪掉 placeholder 純色方塊

**Non-Goals:**

- 不新畫、不換 `assets/icon.ico`
- 不改視窗標題圖示以外的資源（已由 Tauri bundle）
- 不改 tooltip、選單、開窗行為
- 不為 tray 另做小尺寸專用檔；用預設 icon 即可

## Decisions

### 用 default_window_icon，不 include_bytes

`TrayIconBuilder::icon(app.default_window_icon().…)`，來源是 `tauri.conf.json` → `assets/icon.ico`。不另 `include_bytes!`、不加 `image-ico` feature——避免兩份圖、也避免解碼路徑。

若 `default_window_icon()` 為 `None`（理論上 Windows + 已設 bundle.icon 不應發生）：`build_tray` 回傳 `Err`，讓 setup 失敗被既有啟動錯誤路徑處理，不靜默退回藍方塊。

### 刪除 placeholder_icon

函式與「首期不附美術資源」註解一併移除。測試改斷言 `build_tray`／`mod.rs` 呼叫 `default_window_icon`，且不含 `placeholder_icon` 或硬編碼 `0x2b, 0x6c, 0xb0`。

## Implementation Contract

**行為**

- tray 模式啟動後，通知區圖示為章魚（目視與檔案總管中的 telebrain.exe 一致），不是藍方塊。

**介面**

- `build_tray` 簽名不變；內部改讀 `AppHandle`／`App` 的 `default_window_icon`。

**失敗模式**

- 無預設 icon：`build_tray` 失敗，不建藍方塊 tray。

**驗收方式**

- 單元測試：源碼含 `default_window_icon`，不含 `placeholder_icon`。
- 手動：`--tray` 啟動，通知區為章魚圖。

**範圍邊界**

- In scope：`src/tray/mod.rs`。
- Out of scope：換圖檔、選單、關窗、app 殼。

## Risks / Trade-offs

- [風險] 高 DPI／小 tray 尺寸下 ico 多尺寸選取由 OS／Tauri 決定 → 現有 multi-size ico 應足夠；若糊再另補尺寸，不在本 change。
- [風險] `default_window_icon` 為 None → 當啟動失敗處理，比靜默藍方塊好發現。

## Migration Plan

無需遷移。回退：還原 `placeholder_icon()`。

## Open Questions

（無）

