## Context

tray 模式已在 `tauri_app.run` 對 `ExitRequested { code: None }` 呼叫 `api.prevent_exit()`，避免關掉最後一個視窗時結束 process。標題列 X 仍會銷毀 webview。再次開啟走既有「先 close 再建新窗」。使用者要的是關閉＝縮到 tray，不是關 app。真正退出仍是 tray「結束」→ `AppHandle::exit(0)`（有 code，不會被 prevent_exit 擋住）。

`simplify-tray-menu`（parked）會加左鍵開窗；本 change 不依賴它，開窗路徑仍是 `show_settings_window_or_report`。

## Goals / Non-Goals

**Goals:**

- X：視窗從工作列消失，tray 還在，後端繼續
- 之後從 tray 再開同一類視窗
- tray「結束」行為不變

**Non-Goals:**

- 不改最小化按鈕（系統最小化仍可進工作列）
- 不改前景 `--console`（沒有這扇窗）
- 不把視窗改成長駐不重建；tray 再開仍可銷毀隱藏窗再建，以跟上 setup／port 切換後的 URL
- 不改 tray 選單項目（那是 `simplify-tray-menu`）

## Decisions

### CloseRequested 時 prevent_close 並 hide

在 `show_settings_window` 建窗成功後掛 `on_window_event`：`WindowEvent::CloseRequested` 時 `api.prevent_close()`，再 `window.hide()`。視窗物件還在、只是不可見。工作列按鈕隨 hide 消失。不在此呼叫 `AppHandle::exit`。

否決：只靠現有 prevent_exit——那是 process 級後盾，X 仍銷窗，體感像關掉；藏窗才是「縮到 tray」。

### 再次開啟仍重建

`show_settings_window` 若已有同 label 視窗（含隱藏中）先 `close()` 再依當下 URL 新建。隱藏窗的 webview 可能停在舊 `?view=` 或舊 port；重建沿用既有「不長駐」約束。close 隱藏窗會再進 CloseRequested——必須只對「使用者按 X」hide，程式主動 close 要真的銷毀，否則永遠關不掉、無法重建。

做法：用 `AtomicBool` 或視窗上的 flag「下一發 CloseRequested 允許銷毀」。`show_settings_window` 在呼叫 `existing.close()` 前設允許銷毀；X 路徑不設，走 hide。重建後的新窗重新掛 handler，預設 X＝hide。

### ExitRequested prevent_exit 保留

`code.is_none()` 時仍 `prevent_exit()`。若 hide 失敗、視窗真的沒了，process 與 tray 仍在。`exit(0)`／`exit(1)` 帶 code，照走收工。

## Implementation Contract

**行為**

- 使用者按標題列 X：視窗隱藏，tray 在，Telegram／brain／scheduler 不停。
- tray 開啟視窗（或之後的左鍵）：視窗再出現，內容為當下共享 URL。
- tray 結束：既有收工後 process 退出。

**介面**

- `show_settings_window` 為新建窗掛上 CloseRequested → hide（除非標記為允許銷毀）。
- 不新增公開 API。

**失敗模式**

- hide 失敗：記錄 error；若視窗仍被關，prevent_exit 保住 process。
- 無共享 URL 時再開：既有靜默不開窗。

**驗收方式**

- 單元測試：`window.rs` 源碼含 `CloseRequested`、`prevent_close`、`hide()`；含允許銷毀以便程式 `close()` 重建的路徑。
- 手動：開窗按 X → 工作列沒有窗、tray 在、Telegram 仍跑；再開窗看得到；tray 結束才停 process。

**範圍邊界**

- In scope：`src/tray/window.rs` 關閉／隱藏／重建，必要時 `src/main.rs` 的 ExitRequested 註解對齊 spec。
- Out of scope：選單精簡、app 殼、console 模式。

## Risks / Trade-offs

- [風險] 對隱藏窗呼叫 `close()` 再觸發 hide、關不掉 → 用「允許銷毀」旗標區分使用者 X 與程式重建。
- [風險] 隱藏 webview 仍占記憶體 → 接受；再開會重建並清掉舊窗。
- [風險] 與 `simplify-tray-menu` 都碰開窗體驗但不碰同一段邏輯 → 可平行。

## Migration Plan

無需遷移。行為從「X 銷窗、process 可能還在」變成「X 藏窗」。回退：拿掉 CloseRequested handler。

## Open Questions

（無）

