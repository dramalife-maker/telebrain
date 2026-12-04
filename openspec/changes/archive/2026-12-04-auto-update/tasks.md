## 1. 更新核心

- [x] 1.1 先讀 Wails v3.1.0 `pkg/updater` 原始碼確認 API，再於 `services/desktop` 新增更新模組（design「使用 Wails v3 內建更新器搭配 GitHub provider」），落實 Requirement「Update check against GitHub stable releases」：GitHub provider（`checksums.txt`、只接受一個 `telebrain-desktop-v<版號>-windows-amd64.exe`）、草稿／預發布與 404 視為最新、網路錯誤保留上次結果、`dev` 版號停用、狀態機 `idle/available/downloading/ready/error/disabled`、`ready` 時不重複下載。驗證：以 `httptest` 假 GitHub 的單元測試涵蓋 spec 的版本比較表、「Prerelease ignored」「Network error keeps last result」「Checksum mismatch」。
- [x] 1.2 [after: 1.1] 落實 Requirement「Update settings persist」與 design「設定以兩個 app_settings key 儲存」：`domain/settings/registry.go` 註冊 `state.update_auto_check`（預設 true）與 `state.update_skipped_version`（預設空），比照既有單一 key 的 repository 寫法。驗證：暫存資料庫的 repository 測試涵蓋預設值、寫入後重新讀取。
- [x] 1.3 [after: 1.1, 1.2] 排程：Wails `ApplicationStarted` 之後才啟動，啟動後一次、之後每 6 小時；開關關閉時停止排程、手動檢查仍可用。驗證：單元測試以可注入的間隔斷言開關關閉時不觸發、手動仍可。

## 2. 替換與重啟

- [x] 2.1 [after: 1.1] 落實 Requirement「Verified download and self-replacement」的 helper 部分（design「helper 模式在 main 最先判斷」）：`main.go` 的 `main` 第一行呼叫 `updater.HandleHelperMode()`；啟動時清掉 `<exe>.old.*` 殘檔。驗證：單元測試斷言清理函式只刪 `.old.*`；以 grep 確認 `HandleHelperMode` 在 cobra 執行前。
  - spectra-exclude: desktop-self-update / Replacement fails | 替換與 `.bak` 還原是 Wails updater helper 內部行為（`runHelperSwap` 未匯出，由 Wails 自己的測試涵蓋），本專案只呼叫它
- [x] 2.2 [after: 1.1] 落實 Requirement「Restart refused while work is running」：新增彙整忙碌判斷（Brain turn、建議討論、外部同步、agent 排程、追蹤事項），重新啟動並更新時忙碌回 `update_busy` 並寫出哪類工作，狀態維持 `ready`。驗證：單元測試涵蓋「Conversation turn running」與三類工作各自觸發。

- [x] 2.3 [after: 2.2] 落實 Requirement「Previous version kept for manual rollback」：重新啟動並更新交給 helper 前，把目前執行檔複製成旁邊的 `<名稱>.prev.exe`（覆蓋舊的），複製失敗回 `update_backup_failed` 並維持 `ready`；更新區顯示這個檔案的路徑。擁有者 2026-12-04 選 A。驗證：單元測試涵蓋「Copy made before restart」「Copy fails」；`scripts/test-views.cjs` 斷言更新區顯示路徑。

## 3. API 與控制台

- [x] 3.1 [after: 1.3, 2.1, 2.2] 依 design「介面」新增 `/settings/api/update` 系列路由並沿用 `SameOrigin`，落實 Requirement「Update API is local-only」；`/api/status` 加 `updateAvailable`。驗證：controller 測試涵蓋各端點正常路徑、409 錯誤碼、「Cross-origin request refused」。
- [x] 3.2 [after: 3.1] 落實 Requirement「Update notice in the console」：版本標籤的「有新版」標示、設定頁「系統」群組新增「更新」區（說明以 `textContent` 呈現、按鈕依狀態啟用、開關），樣式沿用設定頁既有元件。驗證：`scripts/test-views.cjs` 新增情境涵蓋「Marker shown」「Notes rendered as text」「Skip hides the marker」與按鈕啟用狀態；`docs/design/frontend.md` 若新增檔案則更新載入順序。

- [x] 3.3 [after: 3.2] 擁有者 2026-12-04 回饋：更新區的說明改成像更新紀錄對話框的格式——`### 標題` 成為與對話框相同樣式的分類標籤、`- 項目` 成為條列、其餘行為段落、反引號包住的文字為行內程式碼；一律以 DOM 節點與 `textContent` 建構，不用 innerHTML，原文中的 HTML 照字面顯示；樣式沿用 `views/css/shell.css` 的更新紀錄 class。驗證：`scripts/test-views.cjs` 涵蓋「Notes formatted like the changelog」與既有「Notes rendered as text」。

## 4. 發版流程與文件

- [x] 4.1 更新 `.claude/skills/package-release/SKILL.md`：建置後產出 `dist/telebrain-desktop-v<版號>-windows-amd64.exe` 與 `checksums.txt`（`sha256sum` 格式，產生後自我核對），`gh release create v<版號> --draft` 上傳兩檔、說明取自 CHANGELOG 該版段落；擁有者過目後才推 commit／tag 並轉正式；移除 zip 步驟。驗證：內容審查，步驟中所有對外動作都標明需擁有者同意。
- [x] 4.2 [after: 3.2, 4.1] `AGENTS.md` 記錄更新模組、helper 模式限制與發版產物；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`gofmt -l`、`go vet` 乾淨，`scripts/test-views.cjs` 與契約測試（`GOWORK=off`）全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.2] 擁有者手動安裝 v0.16.0 後，於下一版發布時：控制台出現「有新版」、設定頁可下載、重新啟動並更新後 `/api/status` 版本為新版；有對話進行中時按重新啟動被拒並說明原因。（擁有者已驗收 2026-12-04：0.16.0 一鍵升到 0.17.0+c729155c，旁有 .prev.exe）

