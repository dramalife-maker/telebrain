## Context

- 版本字串由 Makefile 以 `-X main.compileVersion=<tag版號>+<commit>` 注入，`environment.Version()` 取得，`GET /api/status` 回傳；未注入時為 `dev`。
- 系統匣入口：`main.go` 的 cobra root → `cmd/server/tray_windows.go` 的 `runTray`（取得單一執行個體 mutex → 組裝 → `services/desktop` 的 `NewShell` 建立 Wails `application.New` 與系統匣）。目前沒有呼叫 Wails 更新器的 helper 模式。
- go.mod 使用 `github.com/wailsapp/wails/v3 v3.1.0`，模組內含 `pkg/updater`（`updater.go`、`helper*.go`、`verify.go`、`providers/github`）。
- 參考實作：`E:\workspace\github\Claude-Code-Mini-App\internal\desktopupdate\`（Wails v3.0.0-beta.26，API 可能與 v3.1.0 不同；已知限制見該 repo `docs\spectra\changes\archive\2026-10-16-desktop-self-update\design.md`）。
- 控制台右下角版本標籤是 `#runtime-info`（`views/js/shell/status.js` 填入），點擊開更新紀錄對話框（`views/js/shell/changelog.js`）。
- 本機限制目前只有 `controllers/middleware/same_origin.go` 的 `SameOrigin`（只接受 loopback Host 與同源），已套用在 `/settings/api`。
- 沒有全域「是否有工作進行中」的判斷；各自有 `Brain.Busy`／`Brain.AdviceBusy`（services/brain）、`Discussion.Busy`（services/conversation）、`Runner.IsRunning`（services/todosync）。

## Goals / Non-Goals

**Goals:**

- 系統匣版本能發現 GitHub 上的新正式版、提示使用者、下載並驗證、替換執行檔後重新啟動。
- 替換失敗時自動回到舊版，不會留下無法啟動的 exe。
- 有工作進行中時不會被更新打斷。
- 發版流程產出更新器需要的檔案，且對外發布前經擁有者過目。

**Non-Goals:**

- 安裝程式、差分更新、預發布頻道、背景自動下載／自動重啟、Telegram 通知新版。
- `go run .` 或非系統匣（`dev` 版號）執行時的更新。

## Decisions

### 使用 Wails v3 內建更新器搭配 GitHub provider

用 `pkg/updater` 與 `pkg/updater/providers/github`：Repository 為 telebrain 的公開 repo，`ChecksumAsset` 為 `checksums.txt`，`AssetMatcher` 只接受恰好一個 `telebrain-desktop-v<版號>-windows-amd64.exe`。比照 Mini-App 以自訂 HTTP RoundTripper 把草稿或預發布的 `/releases/latest` 視為 404。替代方案：自寫 GitHub API 下載與替換——放棄，Wails 已有 helper 替換與 `.bak` 還原。

### helper 模式在 main 最先判斷

`main.go` 的 `main` 第一行呼叫 `updater.HandleHelperMode()`（環境變數 `WAILS_UPDATER_HELPER=1` 觸發），必須早於 cobra、日誌、資料庫、連接埠、單一執行個體 mutex。helper 等待舊行程結束、把舊 exe 改名 `.bak`、換上新 exe、啟動新版；替換或啟動失敗時還原 `.bak` 並啟動舊版。啟動時清掉 Windows 鎖檔產生的 `<exe>.old.*` 殘檔。

### 檢查排程：啟動後一次、之後每 6 小時

排程在 Wails `ApplicationStarted` 之後才啟動。自動檢查開關關閉時不排程，手動「檢查更新」仍可用。網路錯誤時保留上一次成功的檢查結果並記錄錯誤；404 視為已是最新。

### 更新 API 掛在 /settings/api 並沿用 SameOrigin

更新 API 只接受本機同源請求，沿用既有 `SameOrigin` 中介層（loopback Host＋同源）；不另建 Wails 原生綁定，因為控制台目前所有操作都走同一組 HTTP API。這比擁有者原先說的「原生通道」寬：同一台機器上用瀏覽器開控制台也能觸發。

### 工作進行中判斷

新增一個彙整函式，任一條件成立即視為忙碌：任何主對話／話題／建議討論的 Brain turn 正在進行、建議討論忙碌、外部同步正在執行、agent 排程或追蹤事項正在執行。忙碌時「重新啟動並更新」回 409 並說明是哪一類工作；不排隊、不強制。

### 設定以兩個 app_settings key 儲存

`state.update_auto_check`（布林，預設 true）與 `state.update_skipped_version`（字串，預設空）。在 `domain/settings/registry.go` 註冊，比照既有單一 key 的寫法。

### 發版產出與 GitHub Release 草稿

`package-release` skill 改為：建置後把 exe 複製為 `dist/telebrain-desktop-v<版號>-windows-amd64.exe`，產生同目錄的 `checksums.txt`（`sha256sum` 格式：`<hex>  <檔名>`），以 `gh release create v<版號> --draft` 建草稿並上傳兩個檔，說明取自 CHANGELOG 該版段落；擁有者過目後才推 commit 與 tag、並把草稿轉正式。不再產生 zip。

## Implementation Contract

**行為**

- 啟動約 1 分鐘內與之後每 6 小時檢查一次（開關開啟時）。發現比目前版本新、且不等於略過版號的正式版時，右下角版本標籤後加上「有新版」標示；點擊標籤仍開更新紀錄對話框。
- 設定頁「系統」群組新增「更新」區：目前版本、最新版本、最後檢查時間、狀態文字、更新說明（依更新紀錄對話框的格式，以 DOM 節點與 `textContent` 建構）、「自動檢查更新」開關，以及按鈕「檢查更新」「下載」「重新啟動並更新」「略過這一版」；按鈕依狀態啟用。
- 狀態：`idle`（已是最新）、`available`、`downloading`（含百分比）、`ready`（已下載並驗證）、`error`（含錯誤碼與訊息）、`disabled`（`dev` 版號）。
- 略過後該版不再顯示「有新版」；出現更新的版本時重新提示。

**介面**

- `GET /settings/api/update` → `{ "current": "0.16.0", "latest": "0.16.1", "notes": "…", "state": "available", "progress": 0, "checkedAt": "<RFC3339>", "error": null, "skipped": "", "autoCheck": true }`
- `POST /settings/api/update/check`、`POST /settings/api/update/download`、`POST /settings/api/update/restart`、`POST /settings/api/update/skip`（body `{ "version": "0.16.1" }`）、`PUT /settings/api/update/auto-check`（body `{ "enabled": false }`）。
- `/api/status` 增加 `updateAvailable`（布林），供版本標籤使用。
- 錯誤：restart 忙碌 → 409 `{ "code": "update_busy", "detail": "<哪類工作>" }`；非 `ready` 狀態 restart／download 重複 → 409 `update_state`；`dev` 版號 → 409 `update_disabled`；非本機同源 → 既有 SameOrigin 403。

**失敗模式**

- 網路錯誤：保留上次結果，`error` 帶 `network`，不改變 `latest`。
- SHA256 不符：`error` 帶 `checksum_mismatch`，丟棄下載，狀態回 `available`。
- helper 替換或啟動失敗：還原 `.bak` 啟動舊版，日誌記錄失敗原因。
- `ready` 狀態下不得再呼叫下載（Wails 的 `DownloadAndInstall` 會丟掉已暫存的下載）。

**驗收**

- 單元測試：版本比較與略過、404 與草稿／預發布視為最新、網路錯誤保留上次結果、checksum 不符、忙碌時 restart 回 409、`dev` 版號停用、兩個設定 key 讀寫。測試用 `httptest` 假 GitHub，不連真實網路。
- controller 測試：非同源請求被拒。
- `scripts/test-views.cjs`：有新版時版本標籤顯示標示、更新區按鈕依狀態啟用、說明以純文字呈現。
- 擁有者驗收：用兩個本機建置的版號與草稿以外的測試 release 不可行時，改以假 GitHub 伺服器（環境變數覆寫 BaseURL，僅測試建置可用）手動走一次下載與替換。

**範圍**

- 在內：上列檢查、提示、下載、替換、略過、開關、發版 skill。
- 不在內：安裝程式、Telegram 通知、非 Windows 平台、`go run` 模式。

## Risks / Trade-offs

- [v3.1.0 更新器 API 與 Mini-App 的 beta.26 不同] → 實作前先讀 `pkg/updater` 原始碼，依實際 API 調整；行為契約不變。
- [GitHub API 未驗證速率限制每小時 60 次] → 每 6 小時一次，遠低於限制。
- [防毒或檔案鎖讓替換失敗] → helper 有重試與 `.bak` 還原。
- [SameOrigin 比原生通道寬] → 已在決策說明，僅限本機。

## Migration Plan

- 第一個含更新器的版本（v0.16.0）需擁有者手動替換 exe 一次；之後的版本可自我更新。
- 舊的 zip 發布方式停止；`dist/` 既有 zip 不處理。
- 回滾：發現問題時把 GitHub Release 改回草稿，已更新的使用者手動換回舊 exe（`.bak` 保留到下次更新）。

