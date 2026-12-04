## Why

使用者目前要自己留意新版、手動下載 zip 換 exe。telebrain 的 GitHub repo 是公開的，可以直接用 Wails v3 內建的更新器從 GitHub Releases 取得新版，在控制台提示並一鍵更新。

## What Changes

- 新增自動檢查：啟動後與之後每 6 小時查 GitHub Releases 的最新正式版（草稿、預發布不算）；網路錯誤保留上次結果，查不到發布（404）視為已是最新。
- 控制台右下角版本標籤在有新版時顯示「有新版」；設定頁「系統」群組新增「更新」區，顯示目前版本、最新版本、更新說明（純文字）與狀態，按鈕：檢查更新、下載、重新啟動並更新、略過這一版。
- 下載後以 `checksums.txt` 的 SHA256 比對；重新啟動時由同一個 exe 以更新 helper 模式替換執行檔，失敗從 `.bak` 還原並啟動舊版。
- 有對話、建議、外部同步、agent 排程或追蹤事項正在進行時，拒絕「重新啟動並更新」並說明原因。
- 設定頁加「自動檢查更新」開關（預設開）；app_settings 新增兩個 key：略過的版號、自動檢查開關。
- 更新相關 API 只接受本機同源請求。
- `package-release` skill 改為產出單一 exe 與 `checksums.txt`，並建立 GitHub Release 草稿；擁有者過目後才推 commit、tag 並轉為正式發布。

## Non-Goals

- 不做安裝程式、不做差分更新、不支援預發布頻道。
- 不做背景自動下載或自動重啟；下載與重啟都由使用者按鈕觸發。
- 不做 Telegram 通知新版。
- 第一個含更新器的版本無法自我更新到它自己，需手動安裝一次。

## Capabilities

### New Capabilities

- `desktop-self-update`: 系統匣版本的新版檢查、提示、下載驗證、替換重啟、略過版本與自動檢查開關。

### Modified Capabilities

(none)

## Impact

- Affected specs: desktop-self-update（新增）
- Affected code: main.go、cmd/server/tray_windows.go、services/desktop/（新更新模組）、domain/settings/registry.go、database/repository/、controllers/（更新 API）、routers/console.go、services/brain/、services/conversation/discussion.go、services/todosync/runner.go、views/index.html、views/js/shell/status.js、views/js/settings/、views/css/、scripts/test-views.cjs、.claude/skills/package-release/SKILL.md、AGENTS.md、CHANGELOG.md
- 依賴：github.com/wailsapp/wails/v3/pkg/updater（v3.1.0 已內含，不新增模組）
- 對外：每次發版在 GitHub 建立 Release（需擁有者同意轉正式）

