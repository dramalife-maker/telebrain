## Context

`close-hides-to-tray` 把標題列 X 改成 hide，視窗物件與 label `settings` 仍在。再開卻沿用「先 `close()` 再建同 label」。`close()` 是非同步的，獨立 thread 立刻 `build()` 會撞上 already exists。呼叫端（tray 左鍵／「開啟視窗」、設定模式自動彈窗）都走 `show_settings_window_or_report`。

## Goals / Non-Goals

**Goals:**

- 既有（含隱藏、已可見）視窗再開時顯示並聚焦，不新建
- 共享 URL 若已換成別的（setup↔normal、port），同一扇窗 navigate 過去
- 標題列 X 仍 hide；tray 結束仍收工

**Non-Goals:**

- 不改前景 `--console`
- 不改最小化按鈕行為（系統最小化仍進工作列）
- 不改 app 殼頁面或共享 URL 的寫入時機
- 不為「尚未有窗、兩條 thread 同時第一次 build」另做鎖（該路徑不是這次回報的 bug）

## Decisions

### 既有視窗改為顯示並聚焦

`show_settings_window` 若 `get_webview_window("settings")` 得到既有窗：`show()`、`unminimize()`、`set_focus()`，然後 return。不呼叫 `close()`，不 `WebviewWindowBuilder::build()`。

否決：繼續銷毀再建——這正是 already exists 的來源，且與「舊窗顯示出來」相反。
否決：只 `set_focus()` 不 `show()`——隱藏窗需要 `show()` 才會回到畫面。

### URL 變更時對同一扇窗 navigate

取得既有窗後，用 `parse_external_url` 得到目標網址。若 `existing.url()` 與目標不同，先 `navigate` 再顯示。比較失敗或 `url()` 讀不到時仍 navigate 一次，避免停在舊 port／舊 view。

否決：有舊窗就完全不碰 URL——apply 後 port 或 setup↔normal 切換時會停在死頁。
否決：URL 變了才改回銷毀再建——又回到非同步 `close()` 競態。

### 僅在沒有既有視窗時新建

`get_webview_window` 為 None 時維持現有 `WebviewWindowBuilder` 路徑（尺寸、標題、CloseRequested hide）。獨立 thread 呼叫不變，避開 WebView2 在同步 handler 裡 `build()` 的 deadlock。

### 移除允許銷毀旗標

不再對既有窗 `close()`，`ALLOW_DESTROY_ON_CLOSE` 與「程式重建可銷毀隱藏窗」測試一併刪除。CloseRequested 只剩使用者 X → `prevent_close` + `hide`。

## Implementation Contract

**行為**

- 視窗已存在（隱藏或可見）：再開／左鍵／設定模式自動彈窗 → 同一扇窗出現並取得焦點；必要時 navigate 到當下共享 URL；不出現「建立設定頁視窗失敗」且原因為 label already exists。
- 視窗不存在：新建一扇，行為與現在相同（含 X hide）。
- 無共享 URL：既有靜默不開窗。

**介面**

- 仍只公開 `show_settings_window_or_report`；不新增 tray API。
- `show_settings_window` 內部改分支：既有窗 reuse，無窗才 build。

**失敗模式**

- `show`／`unminimize`／`set_focus`／`navigate` 失敗：走既有 `show_settings_window_or_report` 記錄 error 並 MessageBox，process 繼續。
- 新建失敗（例如 WebView2 未裝）：行為不變。

**驗收方式**

- 單元測試：`window.rs` 源碼含既有窗走 `show`／`unminimize`／`set_focus`，且在該分支不含對既有窗 `close()` 再建；含 `navigate`；不再含 `ALLOW_DESTROY_ON_CLOSE`；CloseRequested hide 測試仍在。
- 手動：開窗按 X → 點 tray 或「開啟視窗」→ 舊窗出現且無錯誤對話框；視窗已在前景再點 tray → 聚焦、不報 already exists。

**範圍邊界**

- In scope：`src/tray/window.rs` 的顯示／reuse／navigate 與對應源碼測試。
- Out of scope：`src/main.rs` 的 tray 事件派發與獨立 thread、app 殼、console 模式。

## Risks / Trade-offs

- [風險] 隱藏 webview 長駐占記憶體 → 接受；與現行 hide 相同，只是不再每次再開拆掉重建。
- [風險] `existing.url()` 在 Windows 上回的字串與傳入 URL 不完全相等，造成多餘 navigate → 比較用解析後的 URL；即使多 navigate 一次也比銷毀再建安全。
- [風險] `show`／`navigate` 從獨立 thread 呼叫 → 與現行 `build()` 相同約束；失敗走既有 report 路徑。

## Migration Plan

無需遷移。回退：恢復 close-then-build 與允許銷毀旗標（不建議）。

## Open Questions

（無）
